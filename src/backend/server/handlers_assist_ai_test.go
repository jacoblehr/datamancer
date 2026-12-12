package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"refinery/src/backend/assist"
)

// scriptedProvider answers with fixed text and can be held until released.
type scriptedProvider struct {
	reply   string
	gate    chan struct{}
	prompts []string
}

func (p *scriptedProvider) Describe() string { return "scripted" }
func (p *scriptedProvider) Complete(ctx context.Context, r assist.Request) (string, error) {
	p.prompts = append(p.prompts, r.Prompt)
	if p.gate != nil {
		select {
		case <-p.gate:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	return p.reply, nil
}

const assistRecipe = "version: workflow.v1\nname: refined\ninputs:\n  - id: main\nsteps:\n  - {id: t, type: transform, op: trim, column: name}\n"

// assistFixture is a server with a scripted provider, an in-memory key store
// (never the real keychain) and one imported dataset.
func assistFixture(t *testing.T, provider *scriptedProvider) (*Server, string, *assist.MemoryKeys) {
	t.Helper()
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	keys := &assist.MemoryKeys{}
	s.assist.keys = keys
	s.assist.newProvider = func(assist.Settings, assist.KeyStore) (assist.Provider, error) { return provider, nil }
	file := filepath.Join(dir, "people.csv")
	if err := os.WriteFile(file, []byte("name,email\n Ada ,ada@example.com\nBob,bob@example.com\n Ada ,ada@example.com\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var ds struct {
		ID string `json:"id"`
	}
	lifecycleRequest(t, s, http.MethodPost, "/import", map[string]any{"source": map[string]any{"type": "file", "filePath": file}}, &ds)
	return s, ds.ID, keys
}

func call(t *testing.T, s *Server, method, path string, body any) (int, []byte) {
	t.Helper()
	data, _ := json.Marshal(body)
	req := httptest.NewRequest(method, path, bytes.NewReader(data))
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

func configure(t *testing.T, s *Server) {
	t.Helper()
	if code, body := call(t, s, http.MethodPut, "/assist/settings", assist.Settings{Kind: assist.KindOpenAI, Model: "m", BaseURL: "http://127.0.0.1:11434/v1"}); code != 200 {
		t.Fatalf("configure: %d %s", code, body)
	}
}

func TestAssistIsOffUntilConfiguredAndSettingsHoldNoKey(t *testing.T) {
	s, id, keys := assistFixture(t, &scriptedProvider{})
	if code, _ := call(t, s, http.MethodPost, "/datasets/"+id+"/assist/prompt", assistGoal{}); code != http.StatusConflict {
		t.Errorf("unconfigured prompt: %d, want 409", code)
	}
	var view assistSettingsView
	_, body := call(t, s, http.MethodGet, "/assist/settings", nil)
	if err := json.Unmarshal(body, &view); err != nil || view.Configured {
		t.Fatalf("fresh settings: %+v %v", view, err)
	}

	if code, _ := call(t, s, http.MethodPut, "/assist/settings", assist.Settings{Kind: assist.KindCLI, Command: "rm"}); code != http.StatusBadRequest {
		t.Errorf("a non-allowlisted command was accepted: %d", code)
	}
	if code, _ := call(t, s, http.MethodPut, "/assist/settings", assist.Settings{Kind: assist.KindAnthropic, Model: "m", LocalOnly: true}); code != http.StatusBadRequest {
		t.Errorf("local-only with a cloud provider was accepted: %d", code)
	}

	if code, _ := call(t, s, http.MethodPut, "/assist/settings", assist.Settings{Kind: assist.KindAnthropic, Model: "claude-x"}); code != 200 {
		t.Fatal("anthropic settings rejected")
	}
	code, body := call(t, s, http.MethodPut, "/assist/key", map[string]string{"key": "sk-never-show-me"})
	if code != 200 || strings.Contains(string(body), "sk-never-show-me") {
		t.Fatalf("store key: %d %s", code, body)
	}
	if stored, _ := keys.Get(assist.KindAnthropic); stored != "sk-never-show-me" {
		t.Error("the key was not stored in the key store")
	}
	_, body = call(t, s, http.MethodGet, "/assist/settings", nil)
	file, _ := os.ReadFile(filepath.Join(s.store.Dir(), "assist.json"))
	for name, text := range map[string]string{"settings response": string(body), "settings file": string(file)} {
		if strings.Contains(text, "sk-never-show-me") {
			t.Errorf("the key appears in the %s", name)
		}
	}
	if err := json.Unmarshal(body, &view); err != nil || !view.KeyStored {
		t.Errorf("keyStored should be true: %+v", view)
	}
	call(t, s, http.MethodDelete, "/assist/key", nil)
	if _, err := keys.Get(assist.KindAnthropic); err == nil {
		t.Error("key was not removed")
	}
}

func TestAssistPromptShowsExactlyWhatIsSentWithoutCellValues(t *testing.T) {
	provider := &scriptedProvider{reply: assistRecipe}
	s, id, _ := assistFixture(t, provider)
	configure(t, s)
	var shown struct {
		Request assist.Request `json:"request"`
		Hash    string         `json:"hash"`
		Local   bool           `json:"local"`
	}
	code, body := call(t, s, http.MethodPost, "/datasets/"+id+"/assist/prompt", assistGoal{Goal: "tidy up"})
	if err := json.Unmarshal(body, &shown); err != nil || code != 200 || !shown.Local {
		t.Fatalf("prompt: %d %s", code, body)
	}
	for _, secret := range []string{"ada@example.com", "bob@example.com", "Bob"} {
		if strings.Contains(shown.Request.Prompt, secret) {
			t.Errorf("the prompt contains the cell value %q", secret)
		}
	}
	if !strings.Contains(shown.Request.Prompt, "Goal: tidy up") || len(provider.prompts) != 0 {
		t.Errorf("prompt text wrong, or the prompt route contacted the provider (%d calls)", len(provider.prompts))
	}
	if shown.Hash != assist.Hash(shown.Request) {
		t.Error("hash does not match the request")
	}
}

func pollJob(t *testing.T, s *Server, id string) assistJob {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		_, body := call(t, s, http.MethodGet, "/assist/jobs/"+id, nil)
		var job assistJob
		if err := json.Unmarshal(body, &job); err != nil {
			t.Fatal(err)
		}
		if job.State != "running" {
			return job
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("job did not finish")
	return assistJob{}
}

func startJob(t *testing.T, s *Server, id, goal string) string {
	t.Helper()
	_, body := call(t, s, http.MethodPost, "/datasets/"+id+"/assist/prompt", assistGoal{Goal: goal})
	var shown struct {
		Hash string `json:"hash"`
	}
	_ = json.Unmarshal(body, &shown)
	code, body := call(t, s, http.MethodPost, "/datasets/"+id+"/assist/generate", assistGoal{Goal: goal, PromptHash: shown.Hash})
	if code != http.StatusAccepted {
		t.Fatalf("generate: %d %s", code, body)
	}
	var started struct {
		JobID string `json:"jobId"`
	}
	_ = json.Unmarshal(body, &started)
	return started.JobID
}

func TestAssistGenerateRunsAsAJobAndRequiresTheShownPrompt(t *testing.T) {
	provider := &scriptedProvider{reply: assistRecipe}
	s, id, _ := assistFixture(t, provider)
	configure(t, s)

	if code, _ := call(t, s, http.MethodPost, "/datasets/"+id+"/assist/generate", assistGoal{Goal: "x", PromptHash: "stale"}); code != http.StatusConflict {
		t.Errorf("a prompt the user was not shown was accepted: %d", code)
	}
	if len(provider.prompts) != 0 {
		t.Fatal("the provider was contacted without a matching prompt hash")
	}
	job := pollJob(t, s, startJob(t, s, id, "tidy"))
	if job.State != "done" || job.Result == nil || !job.Result.Validation.Valid || len(job.Result.Steps) != 1 {
		t.Fatalf("job: %+v", job)
	}
}

func TestAssistInvalidReplyIsReportedNotOffered(t *testing.T) {
	bad := strings.Replace(assistRecipe, "op: trim", "op: nope", 1)
	s, id, _ := assistFixture(t, &scriptedProvider{reply: bad})
	configure(t, s)
	job := pollJob(t, s, startJob(t, s, id, ""))
	if job.State != "done" || job.Result.Validation.Valid || len(job.Result.Steps) != 0 || !job.Result.Retried {
		t.Fatalf("an invalid refinement must come back invalid, retried once, with no steps: %+v", job.Result)
	}
}

func TestAssistAllowsOneRunningJobAndCancelStopsIt(t *testing.T) {
	provider := &scriptedProvider{reply: assistRecipe, gate: make(chan struct{})}
	s, id, _ := assistFixture(t, provider)
	configure(t, s)
	jobID := startJob(t, s, id, "")
	_, body := call(t, s, http.MethodPost, "/datasets/"+id+"/assist/prompt", assistGoal{})
	var shown struct {
		Hash string `json:"hash"`
	}
	_ = json.Unmarshal(body, &shown)
	if code, _ := call(t, s, http.MethodPost, "/datasets/"+id+"/assist/generate", assistGoal{PromptHash: shown.Hash}); code != http.StatusConflict {
		t.Errorf("a second concurrent job was accepted: %d", code)
	}
	call(t, s, http.MethodDelete, "/assist/jobs/"+jobID, nil)
	if job := pollJob(t, s, jobID); job.State != "cancelled" {
		t.Errorf("state after cancel = %s", job.State)
	}
	close(provider.gate)
}
