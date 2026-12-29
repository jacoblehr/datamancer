package server

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"datamancer/src/backend/domain"
)

// columnInbox is an inbox whose workflow trims name and never reads notes,
// after one file with both columns has run.
func columnInbox(t *testing.T) (s *Server, workflowID string, drop func(name, body string), out func(name string) string) {
	t.Helper()
	dir := t.TempDir()
	s, closeServer := lifecycleServer(t, privateDB(t, dir, "metadata.db"))
	t.Cleanup(closeServer)
	inbox := filepath.Join(dir, "inbox")
	if err := os.Mkdir(inbox, 0o700); err != nil {
		t.Fatal(err)
	}
	var wf domain.Workflow
	lifecycleRequest(t, s, http.MethodPost, "/workflows", map[string]any{"name": "Inbox"}, &wf)
	lifecycleRequest(t, s, http.MethodPost, "/workflows/"+wf.ID+"/steps",
		map[string]any{"name": "Trim", "type": "transform", "config": map[string]any{"op": "trim", "column": "name"}}, nil)
	lifecycleRequest(t, s, http.MethodPut, "/workflows/"+wf.ID+"/automation", map[string]any{
		"enabled": true, "folder": inbox, "pattern": "*.csv", "outputPath": filepath.Join(dir, "out", "{input}.csv"),
	}, nil)
	drop = func(name, body string) {
		path := filepath.Join(inbox, name)
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-time.Minute)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	out = func(name string) string {
		data, _ := os.ReadFile(filepath.Join(dir, "out", name))
		return string(data)
	}
	drop("first.csv", "name,notes\n Ada ,a\n")
	s.CheckAutomations(t.Context(), time.Now())
	if out("first.csv") != "name,notes\nAda,a\n" {
		t.Fatalf("first file: %q", out("first.csv"))
	}
	return s, wf.ID, drop, out
}

func latestEvent(t *testing.T, s *Server, workflowID string) domain.AutomationEvent {
	t.Helper()
	a, err := s.store.GetAutomation(workflowID)
	if err != nil || a == nil || len(a.History) == 0 {
		t.Fatalf("history: %+v, %v", a, err)
	}
	return a.History[0]
}

// Watched folder: an unused column may be missing and is listed, a used one
// waits for review, and approving that review may leave the unused one out.
func TestWatchedFolderScopesRequiredColumns(t *testing.T) {
	s, id, drop, out := columnInbox(t)
	drop("unused.csv", "name\n Bo \n")
	s.CheckAutomations(t.Context(), time.Now().Add(time.Minute))
	ev := latestEvent(t, s, id)
	if ev.Status != domain.AutomationSucceeded || !slices.Equal(ev.LeftOut, []string{"notes"}) || out("unused.csv") != "name\nBo\n" {
		t.Fatalf("unused column: %+v %q", ev, out("unused.csv"))
	}

	drop("used.csv", "full\n Cy \n")
	s.CheckAutomations(t.Context(), time.Now().Add(2*time.Minute))
	ev = latestEvent(t, s, id)
	if ev.Status != domain.AutomationNeedsReview || ev.Message != "“name” is not in this file. Review the inbox job to continue." || out("used.csv") != "" {
		t.Fatalf("used column: %+v", ev)
	}
	jobs, err := s.store.ListAutomationJobs(id, domain.AutomationNeedsReview, -1)
	if err != nil || len(jobs) != 1 {
		t.Fatalf("jobs: %+v, %v", jobs, err)
	}
	lifecycleRequest(t, s, http.MethodPost, "/workflows/"+id+"/automation/jobs/"+jobs[0].ID+"/retry", map[string]any{
		"runId": ev.RunID,
		"mappings": map[string]any{"main": []domain.ColumnMapping{
			{ExpectedName: "name", ActualName: "full"}, {ExpectedName: "notes"},
		}},
	}, nil)
	awaitInboxIdle(t, s, id)
	ev = latestEvent(t, s, id)
	if ev.Status != domain.AutomationSucceeded || out("used.csv") != "name\nCy\n" {
		t.Fatalf("approved review: %+v %q", ev, out("used.csv"))
	}
}

// Scheduled: the timed checks that the app and the automate worker run follow
// the same rule.
func TestScheduledRunScopesRequiredColumns(t *testing.T) {
	s, id, drop, out := columnInbox(t)
	// A new file is only picked up once the next check is due.
	a, err := s.store.GetAutomation(id)
	if err != nil {
		t.Fatal(err)
	}
	a.LastCheck = time.Time{}
	if err := s.store.SaveAutomation(a); err != nil {
		t.Fatal(err)
	}
	run := func(event func(domain.AutomationEvent) bool) domain.AutomationEvent {
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			defer close(done)
			s.RunAutomations(ctx, 10*time.Millisecond)
		}()
		defer func() { cancel(); <-done }()
		var latest domain.AutomationEvent
		waitForServerCondition(t, 30*time.Second, func() bool {
			latest = latestEvent(t, s, id)
			return event(latest)
		})
		return latest
	}
	drop("unused.csv", "name\n Bo \n")
	ev := run(func(ev domain.AutomationEvent) bool {
		return ev.File == "unused.csv" && ev.Status != domain.AutomationRunning
	})
	if ev.Status != domain.AutomationSucceeded || !slices.Equal(ev.LeftOut, []string{"notes"}) || out("unused.csv") != "name\nBo\n" {
		t.Fatalf("unused column: %+v %q", ev, out("unused.csv"))
	}
}
