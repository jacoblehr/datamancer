package server

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"datamancer/src/backend/domain"
)

// Time queued for the run slot is not charged to a file; time spent in the slot
// is, per file. Both manual entry points must accept while the slot is held.
func TestInboxExecutionLimitIsPerJob(t *testing.T) {
	for _, mode := range []string{"scheduled", "manual"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
			s.inboxJobTimeLimit = 2 * time.Second
			wfID := setupWatch(t, s, time.Now().Add(-time.Minute))
			a, err := s.store.GetAutomation(wfID)
			if err != nil || a == nil {
				t.Fatalf("automation: %+v, %v", a, err)
			}
			out := filepath.Join(dir, "{input}.csv")
			a.OutputPath = out
			if err := s.store.SaveAutomation(a); err != nil {
				t.Fatal(err)
			}
			second := filepath.Join(a.Folder, "second.csv")
			if err := os.WriteFile(second, []byte("name\nGrace\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			settled := time.Now().Add(-10 * time.Second)
			if err := os.Chtimes(second, settled, settled); err != nil {
				t.Fatal(err)
			}

			base := "/workflows/" + wfID + "/automation"
			unblock := occupyInboxRunLane(t, s)
			if mode == "manual" {
				requireInboxAccepted(t, s, base+"/run")
			} else {
				done := make(chan struct{})
				ctx, cancel := context.WithCancel(t.Context())
				go func() {
					defer close(done)
					s.CheckAutomations(ctx, time.Now())
				}()
				defer func() { cancel(); <-done }()
			}
			// Hold the first run in the slot, past its limit, once it gets there.
			runID := awaitQueuedInboxRun(t, s, wfID, "")
			time.Sleep(s.inboxJobTimeLimit + 200*time.Millisecond)
			if run, err := s.store.GetRun(runID); err != nil || run.Status != domain.RunStatusRunning {
				t.Fatalf("queued run was cut off: %+v, %v", run, err)
			}
			overrunInboxRun(s, unblock)
			job := awaitTimedOutInboxJob(t, s, wfID, 1)
			awaitInboxIdle(t, s, wfID)
			if data, err := os.ReadFile(filepath.Join(dir, "second.csv")); err != nil || string(data) != "name\nGrace\n" {
				t.Fatalf("healthy job did not publish after the first exhausted its budget: %q, %v", data, err)
			}
			if _, err := os.Stat(filepath.Join(dir, "in.csv")); !os.IsNotExist(err) {
				t.Fatalf("timed-out job published output: %v", err)
			}

			if mode == "manual" {
				unblockRetry := occupyInboxRunLane(t, s)
				requireInboxAccepted(t, s, base+"/jobs/"+job.ID+"/retry")
				awaitQueuedInboxRun(t, s, wfID, job.Event.RunID)
				overrunInboxRun(s, unblockRetry)
				awaitTimedOutInboxJob(t, s, wfID, 2)
				awaitInboxIdle(t, s, wfID)
			}
		})
	}
}

// awaitQueuedInboxRun returns the running record of a run other than previous.
func awaitQueuedInboxRun(t *testing.T, s *Server, workflowID, previous string) string {
	t.Helper()
	for range 1000 {
		runs, err := s.store.ListRuns(workflowID)
		if err != nil {
			t.Fatal(err)
		}
		for _, run := range runs {
			if run.ID != previous && run.Status == domain.RunStatusRunning {
				return run.ID
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("no inbox run was queued within 5s")
	return ""
}

// overrunInboxRun gives the queued run the slot and stalls it there, on the
// snapshot lock, until its time limit has passed.
func overrunInboxRun(s *Server, unblock func()) {
	s.snapshotWork.Lock()
	defer s.snapshotWork.Unlock()
	unblock()
	time.Sleep(s.inboxJobTimeLimit + 200*time.Millisecond)
}

func requireInboxAccepted(t *testing.T, s *Server, path string) {
	t.Helper()
	// This helper cancels the request context on response. Work must continue.
	rec := admissionRequest(t, s.localHandler(admissionTestToken, admissionTestPort), http.MethodPost, path, true)
	if rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), `"accepted":true`) {
		t.Fatalf("%s: want 202 Accepted, got %d %s", path, rec.Code, rec.Body.String())
	}
}

func occupyInboxRunLane(t *testing.T, s *Server) func() {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	entered := make(chan struct{})
	job := s.sched.Submit(ctx, "inbox-time-limit-test", func(ctx context.Context) error {
		close(entered)
		<-ctx.Done()
		return ctx.Err()
	})
	release := func() { cancel(); _ = job.Wait() }
	t.Cleanup(release)
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("could not hold scheduler lane")
	}
	return release
}

func awaitTimedOutInboxJob(t *testing.T, s *Server, workflowID string, attempts int) domain.AutomationJob {
	t.Helper()
	for range 1000 {
		jobs, err := s.store.ListAutomationJobs(workflowID, domain.AutomationInterrupted, 2)
		if err != nil {
			t.Fatal(err)
		}
		for _, job := range jobs {
			if job.Event.File == "in.csv" && job.Attempts == attempts {
				if !strings.Contains(job.Event.Message, "per-job execution limit (2s)") || job.Event.RunID == "" {
					t.Fatalf("timed-out attempt lacks run ID or named limit: %+v", job)
				}
				return job
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("inbox job did not time out within 5s")
	return domain.AutomationJob{}
}
