package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"datamancer/src/backend/domain"
)

func TestInboxOutputKeepsFixedDirectory(t *testing.T) {
	dir := t.TempDir()
	inbox := filepath.Join(dir, "inbox")
	if err := os.Mkdir(inbox, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, path string
		allowed    bool
	}{
		{"static output directory", filepath.Join(dir, "output", "{input}-{yyyy-mm-dd}.csv"), true},
		{"template cannot choose directory", filepath.Join(dir, "{input}", "output.csv"), false},
		{"nested inbox directory", filepath.Join(inbox, "output", "report.csv"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateAutomation(&domain.Automation{Folder: inbox, OutputPath: tc.path})
			if (err == nil) != tc.allowed {
				t.Fatalf("allowed = %v, want %v (%v)", err == nil, tc.allowed, err)
			}
		})
	}
}

// The inbox is found under another name even before the output folder exists.
func TestInboxOutputRejectsOtherNamesForTheInbox(t *testing.T) {
	dir := t.TempDir()
	inbox := filepath.Join(dir, "inbox")
	if err := os.Mkdir(inbox, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(inbox, link); err != nil {
		t.Fatal(err)
	}
	// On a case-insensitive filesystem INBOX is the inbox; elsewhere it is not.
	upper := filepath.Join(dir, "INBOX")
	_, upperErr := os.Stat(upper)
	for _, tc := range []struct {
		name, folder, output string
		allowed              bool
	}{
		{"output through a link", inbox, filepath.Join(link, "new", "deeper", "out.csv"), false},
		{"inbox chosen as a link", link, filepath.Join(inbox, "new", "out.csv"), false},
		{"other letter case", inbox, filepath.Join(upper, "new", "out.csv"), upperErr != nil},
		{"beside the inbox", link, filepath.Join(dir, "new", "out.csv"), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateInboxOutput(tc.folder, tc.output)
			if (err == nil) != tc.allowed {
				t.Fatalf("allowed = %v, want %v (%v)", err == nil, tc.allowed, err)
			}
		})
	}
}

// A watched folder runs new files through the workflow once each, writes the
// output, and ignores files that were there before it was turned on.
func TestWatchedFolderRunsNewFiles(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	inbox := filepath.Join(dir, "inbox")
	if err := os.Mkdir(inbox, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string, age time.Duration) {
		path := filepath.Join(inbox, name)
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-age)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	write("old.csv", "name\n x \n", time.Hour)

	var wf domain.Workflow
	lifecycleRequest(t, s, http.MethodPost, "/workflows", map[string]any{"name": "Inbox"}, &wf)
	lifecycleRequest(t, s, http.MethodPost, "/workflows/"+wf.ID+"/steps",
		map[string]any{"name": "Trim", "type": "transform", "config": map[string]any{"op": "trim", "column": "name"}}, nil)

	// Validation.
	rec := httptestDo(s, http.MethodPut, "/workflows/"+wf.ID+"/automation", `{"enabled":true,"folder":"relative"}`)
	if rec != http.StatusUnprocessableEntity {
		t.Fatalf("relative folder: %d", rec)
	}

	out := filepath.Join(dir, "out", "{input}-clean.csv")
	var status AutomationStatus
	lifecycleRequest(t, s, http.MethodPut, "/workflows/"+wf.ID+"/automation", map[string]any{
		"enabled": true, "folder": inbox, "pattern": "*.csv", "outputPath": out,
	}, &status)
	if status.Pending == nil || *status.Pending != 0 {
		t.Fatalf("existing files should count as processed: %+v", status)
	}

	write("march.csv", "name\n  Ada  \n Bob\n", time.Minute)
	write("fresh.csv", "name\n Cy \n", 0) // still being written
	s.CheckAutomations(t.Context(), time.Now())

	a, err := s.store.GetAutomation(wf.ID)
	if err != nil || a == nil {
		t.Fatal(err)
	}
	if len(a.History) != 1 || a.History[0].Status != "succeeded" || a.History[0].File != "march.csv" {
		t.Fatalf("history: %+v", a.History)
	}
	if message := a.History[0].Message; message != "2 rows in → 2 rows out" {
		t.Fatalf("automation message: %q", message)
	}
	got, err := os.ReadFile(filepath.Join(dir, "out", "march-clean.csv"))
	if err != nil || string(got) != "name\nAda\nBob\n" {
		t.Fatalf("output: %q %v", got, err)
	}
	runs, _ := s.store.ListRuns(wf.ID)
	if len(runs) != 1 || runs[0].Status != domain.RunStatusSucceeded {
		t.Fatalf("runs: %+v", runs)
	}
	updated, _ := s.store.GetWorkflow(wf.ID)
	if updated.SelectedInputs[domain.SelectedPrimaryInput] == "" {
		t.Fatal("the newest input should be remembered")
	}

	// The same file does not run twice; the settled fresh file runs next.
	s.CheckAutomations(t.Context(), time.Now().Add(time.Minute))
	a, _ = s.store.GetAutomation(wf.ID)
	if len(a.History) != 2 || a.History[0].File != "fresh.csv" {
		t.Fatalf("second check: %+v", a.History)
	}

	// Run now with nothing new never replays a completed job.
	lifecycleRequest(t, s, http.MethodPost, "/workflows/"+wf.ID+"/automation/run", nil, nil)
	awaitInboxIdle(t, s, wf.ID)
	a, err = s.store.GetAutomation(wf.ID)
	if err != nil || a == nil || len(a.History) != 3 || a.History[0].Status != "skipped" {
		t.Fatalf("run now: %+v, %v", a, err)
	}

	// Disabled automations do nothing.
	lifecycleRequest(t, s, http.MethodPut, "/workflows/"+wf.ID+"/automation", map[string]any{
		"enabled": false, "folder": inbox, "pattern": "*.csv",
	}, nil)
	write("april.csv", "name\nDi\n", time.Minute)
	s.CheckAutomations(t.Context(), time.Now().Add(2*time.Minute))
	a, _ = s.store.GetAutomation(wf.ID)
	if len(a.History) != 3 {
		t.Fatalf("disabled automation ran: %+v", a.History)
	}
}

// A comparison with identical inputs publishes zero findings, not zero cleaned rows.
func TestWatchedFolderReportsFinalCompareFindings(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	inbox := filepath.Join(dir, "inbox")
	if err := os.Mkdir(inbox, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(path, contents string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var project domain.Project
	lifecycleRequest(t, s, http.MethodPost, "/projects", map[string]string{"name": "Inbox compare"}, &project)
	recipePath := filepath.Join(dir, "compare.recipe.yaml")
	write(recipePath, `version: workflow.v1
name: Compare inbox
inputs:
  - id: main
    columns:
      - {name: id, type: integer, required: true}
      - {name: value, type: string, required: true}
  - id: reference
    columns:
      - {name: id, type: integer, required: true}
      - {name: value, type: string, required: true}
steps:
  - id: compare
    op: compare
    params:
      input: reference
      keys: [{expected: id, actual: id}]
      fields: [{expected: value, actual: value}]
`)
	var wf domain.Workflow
	lifecycleRequest(t, s, http.MethodPost, "/workflows/import", map[string]string{"filePath": recipePath, "projectId": project.ID}, &wf)
	referencePath := filepath.Join(dir, "reference.csv")
	const input = "id,value\n1,paid\n2,open\n"
	write(referencePath, input)
	reference := importForParity(t, s, referencePath, project.ID)
	wf.SelectedInputs = map[string]string{"reference": reference.ID}
	if err := s.store.SaveWorkflow(&wf); err != nil {
		t.Fatal(err)
	}
	lifecycleRequest(t, s, http.MethodPut, "/workflows/"+wf.ID+"/automation", map[string]any{
		"enabled": true, "folder": inbox, "pattern": "*.csv",
	}, nil)
	write(filepath.Join(inbox, "batch.csv"), input)
	s.CheckAutomations(t.Context(), time.Now().Add(time.Minute))
	automation, err := s.store.GetAutomation(wf.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(automation.History) != 1 || automation.History[0].Status != domain.AutomationSucceeded || automation.History[0].Message != "2 rows in → 0 findings written" {
		t.Fatalf("history: %+v", automation.History)
	}
}

func TestInboxRecoveryAndNoClobber(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "metadata.db")
	s, _ := lifecycleServer(t, db)
	var wf domain.Workflow
	lifecycleRequest(t, s, http.MethodPost, "/workflows", map[string]any{"name": "Recovery"}, &wf)
	inbox := filepath.Join(dir, "inbox")
	if err := os.Mkdir(inbox, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(inbox, "source.json")
	if err := os.WriteFile(path, []byte(`[ {"name":"Ada"} ]`), 0600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Minute)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "result.csv")
	base := "/workflows/" + wf.ID + "/automation"
	lifecycleRequest(t, s, http.MethodPut, base, map[string]any{
		"enabled": true, "folder": inbox, "outputPath": out, "runExisting": true,
	}, nil)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	key := fmt.Sprintf("%d:%d", info.ModTime().UnixNano(), info.Size())
	job := &domain.AutomationJob{ID: inboxJobID(wf.ID, path, key), WorkflowID: wf.ID, Path: path, FileKey: key,
		State: domain.AutomationRunning, UpdatedAt: old, Attempts: 1,
		Event: domain.AutomationEvent{File: "source.json", Output: out}}
	if err := s.store.SaveAutomationJob(job); err != nil {
		t.Fatal(err)
	}
	reopened, _ := lifecycleServer(t, db)
	reopened.CheckAutomations(t.Context(), time.Now()) // interruption before publication
	var got AutomationStatus
	lifecycleRequest(t, reopened, http.MethodGet, base, nil, &got)
	if len(got.Jobs) != 1 || got.Jobs[0].State != domain.AutomationInterrupted || got.Jobs[0].Attempts != 1 {
		t.Fatalf("expected explicit interrupted state: %+v", got.Jobs)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("unexpected automatic export: %v", err)
	}
	// Simulate interruption after publication but before saving completion.
	if err := os.WriteFile(out, []byte("already published"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := reopened.store.SaveAutomationJob(job); err != nil {
		t.Fatal(err)
	}
	reopened.CheckAutomations(t.Context(), time.Now())
	retry := base + "/jobs/" + job.ID + "/retry"
	lifecycleRequest(t, reopened, http.MethodPost, retry, nil, nil)
	awaitInboxIdle(t, reopened, wf.ID)
	retried, err := reopened.store.GetAutomationJob(wf.ID, job.ID)
	if err != nil || retried == nil || retried.State != domain.AutomationFailed || !strings.Contains(retried.Event.Message, "output already exists") {
		t.Fatalf("expected actionable collision: %+v", retried)
	}
	if data, err := os.ReadFile(out); err != nil || string(data) != "already published" {
		t.Fatalf("output overwritten: %q %v", data, err)
	}
	if err := os.Remove(out); err != nil {
		t.Fatal(err)
	}
	lifecycleRequest(t, reopened, http.MethodPost, retry, nil, nil)
	awaitInboxIdle(t, reopened, wf.ID)
	retried, err = reopened.store.GetAutomationJob(wf.ID, job.ID)
	if err != nil || retried == nil || retried.State != domain.AutomationSucceeded || retried.Attempts != 3 {
		t.Fatalf("retry: %+v", retried)
	}
}

func httptestDo(s *Server, method, path, body string) int {
	req := httptestRequest(method, path, body)
	rec := newRecorder()
	s.mux.ServeHTTP(rec, req)
	return rec.Code
}

func httptestRequest(method, path, body string) *http.Request {
	return httptest.NewRequest(method, path, strings.NewReader(body))
}

func newRecorder() *httptest.ResponseRecorder { return httptest.NewRecorder() }
