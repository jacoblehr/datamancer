package server

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"refinery/src/backend/domain"
	"refinery/src/backend/scheduler"
)

func TestBusyInboxDoesNotBlockLaterPolls(t *testing.T) {
	s, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "metadata.db"))
	occupied := make(chan struct{})
	_, err := s.sched.Submit(scheduler.QueueLocalTransform, func(ctx context.Context) error {
		close(occupied)
		<-ctx.Done()
		return ctx.Err()
	}, scheduler.WithIDs("hold-transform-lane", "", ""))
	if err != nil {
		t.Fatal(err)
	}
	defer s.sched.CancelByRun("hold-transform-lane")
	select {
	case <-occupied:
	case <-time.After(5 * time.Second):
		t.Fatal("scheduler blocker did not start")
	}

	first := setupWatch(t, s, time.Now().Add(-time.Minute))
	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		s.RunAutomations(ctx, 10*time.Millisecond)
	}()
	defer func() {
		cancel()
		s.sched.CancelByRun("hold-transform-lane")
		<-stopped
	}()
	awaitInboxJob(t, s, first, domain.AutomationRunning)

	// This inbox wasn't present on the first tick. Its file isn't settled, so
	// finding it queued proves another tick ran without needing the transform lane.
	second := setupWatch(t, s, time.Now().Add(time.Hour))
	awaitInboxJob(t, s, second, domain.AutomationQueued)
	jobs, err := s.store.ListAutomationJobs(first, "", -1)
	if err != nil || len(jobs) != 1 || jobs[0].State != domain.AutomationRunning || jobs[0].Attempts != 1 {
		t.Fatalf("busy inbox attempt was replaced or recovered: %+v, %v", jobs, err)
	}

	cancel()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("poller didn't stop while its attempt was queued")
	}
	awaitInboxJob(t, s, first, domain.AutomationInterrupted)
}

func setupWatch(t *testing.T, s *Server, modified time.Time) string {
	t.Helper()
	folder := t.TempDir()
	input := filepath.Join(folder, "in.csv")
	if err := os.WriteFile(input, []byte("name\nAda\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(input, modified, modified); err != nil {
		t.Fatal(err)
	}
	wf := &domain.Workflow{Name: "Automation concurrency test"}
	if err := s.store.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	if err := s.store.SaveAutomation(&domain.Automation{WorkflowID: wf.ID, Enabled: true, Trigger: domain.TriggerWatch, Folder: folder}); err != nil {
		t.Fatal(err)
	}
	return wf.ID
}

func awaitInboxJob(t *testing.T, s *Server, workflowID, state string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		jobs, err := s.store.ListAutomationJobs(workflowID, "", -1)
		if err != nil {
			t.Fatal(err)
		}
		if len(jobs) == 1 && jobs[0].State == state {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("workflow %q never reached %q: %+v", workflowID, state, jobs)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestAutomationLocksCancelWaitingRequest(t *testing.T) {
	var locks automationLocks
	release, _ := locks.tryAcquire("busy")
	defer release()
	other, _ := locks.tryAcquire("another")
	if other == nil {
		t.Fatal("unrelated inbox was blocked")
	}
	other()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if acquired := locks.acquire(ctx, "busy"); acquired != nil {
		acquired()
		t.Fatal("already-held inbox was acquired")
	}
}
