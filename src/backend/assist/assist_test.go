package assist

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"refinery/src/backend/domain"
	"refinery/src/backend/generate"
)

const goodRecipe = "version: workflow.v1\nname: x\ninputs:\n  - id: main\nsteps:\n  - {id: t, type: transform, op: trim, column: name}\n"

func TestSettingsValidation(t *testing.T) {
	cases := []struct {
		name string
		s    Settings
		ok   bool
	}{
		{"off", Settings{}, true},
		{"openai needs a model", Settings{Kind: KindOpenAI}, false},
		{"openai", Settings{Kind: KindOpenAI, Model: "m"}, true},
		{"bad scheme", Settings{Kind: KindOpenAI, Model: "m", BaseURL: "file:///etc"}, false},
		{"credentials in url", Settings{Kind: KindOpenAI, Model: "m", BaseURL: "http://u:p@host"}, false},
		{"cli claude", Settings{Kind: KindCLI, Command: "claude"}, true},
		{"cli arbitrary command", Settings{Kind: KindCLI, Command: "sh"}, false},
		{"cli path", Settings{Kind: KindCLI, Command: "/bin/claude"}, false},
		{"key env must be a name", Settings{Kind: KindAnthropic, Model: "m", KeyEnv: "KEY=secret"}, false},
		{"local-only allows loopback", Settings{Kind: KindOpenAI, Model: "m", BaseURL: "http://127.0.0.1:11434/v1", LocalOnly: true}, true},
		{"local-only allows localhost", Settings{Kind: KindOpenAI, Model: "m", BaseURL: "http://localhost:1234/v1", LocalOnly: true}, true},
		{"local-only refuses cloud", Settings{Kind: KindOpenAI, Model: "m", LocalOnly: true}, false},
		{"local-only refuses anthropic", Settings{Kind: KindAnthropic, Model: "m", LocalOnly: true}, false},
		{"local-only refuses cli", Settings{Kind: KindCLI, Command: "claude", LocalOnly: true}, false},
		{"lookalike host is not local", Settings{Kind: KindOpenAI, Model: "m", BaseURL: "http://localhost.evil.example/v1", LocalOnly: true}, false},
	}
	for _, c := range cases {
		if err := c.s.Validate(); (err == nil) != c.ok {
			t.Errorf("%s: err = %v, want ok=%v", c.name, err, c.ok)
		}
	}
}

func TestSettingsFileIsPrivateAndHoldsNoKey(t *testing.T) {
	dir := t.TempDir()
	if err := SaveSettings(dir, Settings{Kind: KindOpenAI, Model: "m", KeyEnv: "MY_KEY"}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, "assist.json"))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("settings file mode = %v", info.Mode().Perm())
	}
	got, err := LoadSettings(dir)
	if err != nil || got.Model != "m" || got.KeyEnv != "MY_KEY" {
		t.Fatalf("load: %+v %v", got, err)
	}
	if err := SaveSettings(dir, Settings{Kind: KindCLI, Command: "rm"}); err == nil {
		t.Error("saved invalid settings")
	}
	if empty, err := LoadSettings(t.TempDir()); err != nil || empty.Configured() {
		t.Errorf("missing file should mean not configured: %+v %v", empty, err)
	}
}

func TestOpenAICompatibleRequestAndLocalNeedsNoKey(t *testing.T) {
	var gotAuth string
	var gotBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"hello"}}]}`))
	}))
	defer server.Close()
	p, err := New(Settings{Kind: KindOpenAI, Model: "llama", BaseURL: server.URL + "/v1"}, &MemoryKeys{})
	if err != nil {
		t.Fatalf("a local server should not need a key: %v", err)
	}
	reply, err := p.Complete(context.Background(), Request{System: "s", Prompt: "p"})
	if err != nil || reply != "hello" {
		t.Fatalf("reply %q err %v", reply, err)
	}
	if gotAuth != "" {
		t.Errorf("sent an Authorization header with no key: %q", gotAuth)
	}
	messages, _ := gotBody["messages"].([]any)
	if gotBody["model"] != "llama" || len(messages) != 2 {
		t.Errorf("body: %+v", gotBody)
	}
}

func TestAnthropicRequestShape(t *testing.T) {
	var headers http.Header
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers = r.Header.Clone()
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"hi "},{"type":"text","text":"there"}]}`))
	}))
	defer server.Close()
	keys := &MemoryKeys{}
	_ = keys.Set(KindAnthropic, "sk-test-123")
	p, err := New(Settings{Kind: KindAnthropic, Model: "claude-x", BaseURL: server.URL}, keys)
	if err != nil {
		t.Fatal(err)
	}
	reply, err := p.Complete(context.Background(), Request{System: "sys", Prompt: "user text"})
	if err != nil || reply != "hi there" {
		t.Fatalf("reply %q err %v", reply, err)
	}
	if headers.Get("x-api-key") != "sk-test-123" || headers.Get("anthropic-version") == "" || body["system"] != "sys" {
		t.Errorf("headers %v body %+v", headers, body)
	}
}

func TestCloudProviderWithoutKeyIsRefusedBeforeAnyRequest(t *testing.T) {
	t.Setenv("ASSIST_TEST_KEY", "")
	if _, err := New(Settings{Kind: KindOpenAI, Model: "m", KeyEnv: "ASSIST_TEST_KEY"}, &MemoryKeys{}); err == nil {
		t.Fatal("expected an error without a key")
	}
	t.Setenv("ASSIST_TEST_KEY", "from-env")
	if _, err := New(Settings{Kind: KindOpenAI, Model: "m", KeyEnv: "ASSIST_TEST_KEY"}, &MemoryKeys{}); err != nil {
		t.Fatalf("env key should work: %v", err)
	}
}

func TestErrorsNeverContainTheKeyAndRedirectsAreNotFollowed(t *testing.T) {
	var followed atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { followed.Store(true) }))
	defer target.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect/chat/completions" {
			http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"bad key sk-secret-999 rejected"}}`))
	}))
	defer server.Close()
	keys := &MemoryKeys{}
	_ = keys.Set(KindOpenAI, "sk-secret-999")
	p, _ := New(Settings{Kind: KindOpenAI, Model: "m", BaseURL: server.URL}, keys)
	_, err := p.Complete(context.Background(), Request{})
	if err == nil || strings.Contains(err.Error(), "sk-secret-999") || !strings.Contains(err.Error(), "401") {
		t.Fatalf("error should name the status and hide the key: %v", err)
	}
	p, _ = New(Settings{Kind: KindOpenAI, Model: "m", BaseURL: server.URL + "/redirect"}, keys)
	if _, err := p.Complete(context.Background(), Request{}); err == nil {
		t.Error("a redirect response should be an error")
	}
	if followed.Load() {
		t.Error("followed a redirect, which would forward the key")
	}
}

type fakeProvider struct {
	replies []string
	prompts []string
}

func (f *fakeProvider) Describe() string { return "fake" }
func (f *fakeProvider) Complete(_ context.Context, r Request) (string, error) {
	f.prompts = append(f.prompts, r.Prompt)
	if len(f.replies) == 0 {
		return "", errors.New("no reply")
	}
	reply := f.replies[0]
	f.replies = f.replies[1:]
	return reply, nil
}

func TestRefineAcceptsValidReplyAndExtractsFences(t *testing.T) {
	p := &fakeProvider{replies: []string{"Here you go:\n```yaml\n" + goodRecipe + "```\nEnjoy."}}
	result, err := Refine(context.Background(), p, Request{System: "s", Prompt: "p"})
	if err != nil || !result.Validation.Valid || result.Retried || len(result.Steps) != 1 || result.Steps[0].Config["op"] != "trim" {
		t.Fatalf("result %+v err %v", result, err)
	}
}

func TestRefineRetriesOnceWithTheErrorsThenGivesUp(t *testing.T) {
	bad := strings.Replace(goodRecipe, "op: trim", "op: trimm", 1)
	p := &fakeProvider{replies: []string{bad, goodRecipe}}
	result, err := Refine(context.Background(), p, Request{Prompt: "p"})
	if err != nil || !result.Retried || !result.Validation.Valid || len(p.prompts) != 2 || !strings.Contains(p.prompts[1], "unknown operation") {
		t.Fatalf("retry: %+v err %v prompts %d", result, err, len(p.prompts))
	}
	p = &fakeProvider{replies: []string{bad, bad, goodRecipe}}
	result, err = Refine(context.Background(), p, Request{Prompt: "p"})
	if err != nil || result.Validation.Valid || len(result.Steps) != 0 || len(p.prompts) != 2 {
		t.Fatalf("a second failure must not be repaired or retried again: %+v err %v prompts %d", result, err, len(p.prompts))
	}
}

func TestBuildRequestContainsNoCellValuesAndRefusesSamples(t *testing.T) {
	profile := &domain.InspectResult{File: "a.csv", Rows: 2, Columns: []domain.InspectColumn{{Name: "email", Type: domain.ColumnTypeString}}}
	draft, err := generate.FromInspect(profile)
	if err != nil {
		t.Fatal(err)
	}
	req, err := BuildRequest(Input{Goal: "tidy", Profile: profile, Draft: draft})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Goal: tidy", `"name":"email"`, "workflow.v1", "Step catalog"} {
		if !strings.Contains(req.Prompt, want) {
			t.Errorf("prompt is missing %q", want)
		}
	}
	if Hash(req) != Hash(req) || Hash(req) == Hash(Request{System: req.System, Prompt: req.Prompt + "x"}) {
		t.Error("hash must be stable and change with the text")
	}
	profile.SamplesIncluded = true
	if _, err := BuildRequest(Input{Profile: profile, Draft: draft}); err == nil {
		t.Error("a profile with samples must be refused")
	}
}

// writeFakeCLI puts a `claude` script on PATH that records how it was called.
func writeFakeCLI(t *testing.T, name, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell script stand-in")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir
}

func TestCLIProviderRunsToollessInAScratchDirectory(t *testing.T) {
	record := filepath.Join(t.TempDir(), "record")
	writeFakeCLI(t, "claude", `{ pwd; echo "$@"; cat; } > `+record+`
echo "version: workflow.v1"
`)
	p, err := New(Settings{Kind: KindCLI, Command: "claude", Model: "sonnet"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	reply, err := p.Complete(context.Background(), Request{System: "SYS", Prompt: "PROMPT"})
	if err != nil || !strings.Contains(reply, "workflow.v1") {
		t.Fatalf("reply %q err %v", reply, err)
	}
	raw, _ := os.ReadFile(record)
	text := string(raw)
	cwd := strings.SplitN(text, "\n", 2)[0]
	if wd, _ := os.Getwd(); cwd == wd || !strings.Contains(cwd, "refinery-assist-") {
		t.Errorf("ran in %q, want a scratch directory", cwd)
	}
	for _, want := range []string{"-p", "--tools", "--no-session-persistence", "--model sonnet", "SYS", "PROMPT"} {
		if !strings.Contains(text, want) {
			t.Errorf("claude call is missing %q:\n%s", want, text)
		}
	}
	if _, err := os.Stat(cwd); err == nil {
		t.Error("scratch directory was not removed")
	}
}

func TestCLIProviderReportsMissingAndFailingCommands(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	p, _ := New(Settings{Kind: KindCLI, Command: "codex"}, nil)
	if _, err := p.Complete(context.Background(), Request{}); err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Errorf("missing command: %v", err)
	}
	writeFakeCLI(t, "claude", "echo 'not logged in' >&2\nexit 3\n")
	p, _ = New(Settings{Kind: KindCLI, Command: "claude"}, nil)
	if _, err := p.Complete(context.Background(), Request{}); err == nil || !strings.Contains(err.Error(), "not logged in") {
		t.Errorf("failing command: %v", err)
	}
}

func TestAssistantIsToldToUseSQLExpressionsNeverClassic(t *testing.T) {
	for _, want := range []string{"lang: sql", "Never use the classic expression language", "legacy"} {
		if !strings.Contains(System, want) {
			t.Errorf("the system prompt should say %q", want)
		}
	}
	if strings.Contains(System, "no arithmetic, no and/or).") {
		t.Error("the system prompt still describes the classic limits as the rule")
	}
}
