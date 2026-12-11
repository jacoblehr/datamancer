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

	"refinery/src/backend/domain"
)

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
	rec := httptestDo(s, http.MethodPut, "/workflows/"+wf.ID+"/automation", `{"enabled":true,"trigger":"watch","folder":"relative"}`)
	if rec != http.StatusUnprocessableEntity {
		t.Fatalf("relative folder: %d", rec)
	}
	rec = httptestDo(s, http.MethodPut, "/workflows/"+wf.ID+"/automation", `{"enabled":true,"trigger":"schedule","folder":"`+inbox+`","schedule":"61 * * * *"}`)
	if rec != http.StatusUnprocessableEntity {
		t.Fatalf("bad schedule: %d", rec)
	}

	out := filepath.Join(dir, "out", "{input}-clean.csv")
	var status AutomationStatus
	lifecycleRequest(t, s, http.MethodPut, "/workflows/"+wf.ID+"/automation", map[string]any{
		"enabled": true, "trigger": "watch", "folder": inbox, "pattern": "*.csv", "outputPath": out,
	}, &status)
	if status.Pending != 0 {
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

	// Run now with nothing new reruns the newest file.
	var result struct {
		Events []domain.AutomationEvent `json:"events"`
	}
	lifecycleRequest(t, s, http.MethodPost, "/workflows/"+wf.ID+"/automation/run", nil, &result)
	if len(result.Events) != 1 || result.Events[0].Status != "succeeded" {
		t.Fatalf("run now: %+v", result.Events)
	}

	// Disabled automations do nothing.
	lifecycleRequest(t, s, http.MethodPut, "/workflows/"+wf.ID+"/automation", map[string]any{
		"enabled": false, "trigger": "watch", "folder": inbox, "pattern": "*.csv",
	}, nil)
	write("april.csv", "name\nDi\n", time.Minute)
	s.CheckAutomations(t.Context(), time.Now().Add(2*time.Minute))
	a, _ = s.store.GetAutomation(wf.ID)
	if len(a.History) != 3 {
		t.Fatalf("disabled automation ran: %+v", a.History)
	}
}

// A schedule only checks the folder when a scheduled minute has passed.
func TestScheduledAutomationRunsWhenDue(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	var wf domain.Workflow
	lifecycleRequest(t, s, http.MethodPost, "/workflows", map[string]any{"name": "Nightly"}, &wf)
	// Scheduled an hour from now, so the test's files are already settled.
	at := time.Now().Truncate(time.Minute).Add(time.Hour)
	lifecycleRequest(t, s, http.MethodPut, "/workflows/"+wf.ID+"/automation", map[string]any{
		"enabled": true, "trigger": "schedule", "folder": dir, "pattern": "*.csv", "schedule": fmt.Sprintf("%d %d * * *", at.Minute(), at.Hour()),
	}, nil)
	a, _ := s.store.GetAutomation(wf.ID)
	a.LastCheck = at.Add(-time.Hour)
	if err := s.store.SaveAutomation(a); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "d.csv"), []byte("name\nA\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	_ = os.Chtimes(filepath.Join(dir, "d.csv"), old, old)

	s.CheckAutomations(t.Context(), at.Add(-time.Minute))
	if a, _ = s.store.GetAutomation(wf.ID); len(a.History) != 0 {
		t.Fatalf("ran before the scheduled time: %+v", a.History)
	}
	s.CheckAutomations(t.Context(), at.Add(30*time.Second))
	if a, _ = s.store.GetAutomation(wf.ID); len(a.History) != 1 || a.History[0].Status != "succeeded" {
		t.Fatalf("scheduled run: %+v", a.History)
	}
	// Next day, nothing new: recorded as skipped.
	s.CheckAutomations(t.Context(), at.Add(24*time.Hour+time.Minute))
	if a, _ = s.store.GetAutomation(wf.ID); len(a.History) != 2 || !strings.Contains(a.History[0].Message, "no new files") {
		t.Fatalf("second day: %+v", a.History)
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
