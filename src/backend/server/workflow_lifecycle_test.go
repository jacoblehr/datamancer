package server

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/store"
)

// Hold the scheduler lane so a manual run and a real inbox attempt are
// outstanding when each DELETE arrives. Neither may publish after deletion.
func TestWorkflowAndProjectDeletionDrainWork(t *testing.T) {
	for _, scope := range []string{"workflows", "projects"} {
		t.Run(scope, func(t *testing.T) {
			dir := t.TempDir()
			s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
			var projectID string
			if scope == "projects" {
				var project domain.Project
				lifecycleRequest(t, s, http.MethodPost, "/projects", map[string]string{"name": "Inbox project", "directory": t.TempDir()}, &project)
				projectID = project.ID
			}
			var wf domain.Workflow
			lifecycleRequest(t, s, http.MethodPost, "/workflows", map[string]string{"name": "Inbox", "projectId": projectID}, &wf)
			runWorkflowID := wf.ID
			if scope == "projects" {
				var sibling domain.Workflow
				lifecycleRequest(t, s, http.MethodPost, "/workflows", map[string]string{"name": "Sibling", "projectId": projectID}, &sibling)
				runWorkflowID = sibling.ID
			}
			folder := t.TempDir()
			input, output := filepath.Join(folder, "in.csv"), filepath.Join(dir, "out.csv")
			if err := os.WriteFile(input, []byte("name\nAda\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			settled := time.Now().Add(-time.Minute)
			if err := os.Chtimes(input, settled, settled); err != nil {
				t.Fatal(err)
			}
			if err := s.store.SaveAutomation(&domain.Automation{WorkflowID: wf.ID, Enabled: true, Folder: folder, OutputPath: output}); err != nil {
				t.Fatal(err)
			}

			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			lane := make(chan struct{})
			blocker := s.sched.Submit(ctx, "unrelated-lane", func(ctx context.Context) error {
				close(lane)
				<-ctx.Done()
				return ctx.Err()
			})
			defer func() { cancel(); _ = blocker.Wait() }()
			select {
			case <-lane:
			case <-ctx.Done():
				t.Fatal("scheduler blocker did not enter")
			}
			var run domain.Run
			lifecycleRequest(t, s, http.MethodPost, "/workflows/"+runWorkflowID+"/run", map[string]any{}, &run)
			checked := make(chan struct{})
			go func() {
				defer close(checked)
				s.CheckAutomations(ctx, time.Now())
			}()
			defer func() { cancel(); <-checked }()
			awaitInboxJob(t, s, wf.ID, domain.AutomationRunning)
			jobs, err := s.store.ListAutomationJobs(wf.ID, "", 1)
			if err != nil || len(jobs) != 1 {
				t.Fatalf("registered inbox job: %+v, %v", jobs, err)
			}

			id := wf.ID
			if projectID != "" {
				id = projectID
			}
			rec := admissionRequest(t, s.localHandler(admissionTestToken, admissionTestPort), http.MethodDelete, "/"+scope+"/"+id, true)
			if rec.Code != http.StatusNoContent {
				t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
			}
			<-checked
			assertDeletedWorkflowWork(t, s, wf.ID)
			assertDeletedWorkflowWork(t, s, runWorkflowID)
			if _, err := os.Stat(output); !os.IsNotExist(err) {
				t.Fatalf("deleted inbox published output: %v", err)
			}
			if err := s.store.SaveRun(&run); !errors.Is(err, store.ErrNotFound) {
				t.Errorf("late run save: %v", err)
			}
			if err := s.store.SaveAutomationJob(&jobs[0]); !errors.Is(err, store.ErrNotFound) {
				t.Errorf("late inbox job save: %v", err)
			}
			assertDeletedWorkflowWork(t, s, wf.ID)
			assertDeletedWorkflowWork(t, s, runWorkflowID)
		})
	}
}

func assertDeletedWorkflowWork(t *testing.T, s *Server, id string) {
	t.Helper()
	if _, err := s.store.GetWorkflow(id); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("workflow %q: want not found, got %v", id, err)
	}
	if runs, err := s.store.ListRuns(id); err != nil || len(runs) != 0 {
		t.Errorf("orphan runs for %q: %+v, %v", id, runs, err)
	}
	if a, err := s.store.GetAutomation(id); err != nil || a != nil {
		t.Errorf("orphan automation for %q: %+v, %v", id, a, err)
	}
	if jobs, err := s.store.ListAutomationJobs(id, "", 10); err != nil || len(jobs) != 0 {
		t.Errorf("orphan inbox jobs for %q: %+v, %v", id, jobs, err)
	}
}

// An expired deletion must not remove records while a cancelled worker still
// owns them; its scope must be reusable on a later deletion attempt.
func TestDeletionDoesNotRemoveBeforeWorkerDrains(t *testing.T) {
	s, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "metadata.db"))
	saveWorkflowFixtures(t, s.store, "wf")
	worker, finish, err := s.startWorkflowWork(t.Context(), t.Context(), "wf")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	remove := func() error { return s.store.DeleteWorkflow("wf") }
	err = s.deleteWhenQuiet(ctx, deletionScope{id: "wf"}, remove)
	finish()
	if !errors.Is(err, context.DeadlineExceeded) || worker.Err() == nil {
		t.Fatalf("expected cancellation and expired drain, got %v, %v", worker.Err(), err)
	}
	if _, err := s.store.GetWorkflow("wf"); err != nil {
		t.Fatalf("workflow removed while worker had not released: %v", err)
	}
	if err := s.deleteWhenQuiet(t.Context(), deletionScope{id: "wf"}, remove); err != nil {
		t.Fatalf("delete retry: %v", err)
	}
}
