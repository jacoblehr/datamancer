package scheduler_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"refinery/src/backend/scheduler"
)

// ── Submit / state transitions ────────────────────────────────────────────────

func TestSubmit_JobSucceeds(t *testing.T) {
	s := scheduler.New()
	done := make(chan struct{})
	job, err := s.Submit(scheduler.QueueLocalTransform, func(ctx context.Context) error {
		close(done)
		return nil
	})
	if err != nil {
		t.Fatalf("Submit() error = %v", err)
	}
	if job == nil {
		t.Fatal("expected non-nil job")
	}

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("job did not complete in time")
	}

	// Poll for terminal state
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		j, ok := s.GetJob(job.ID)
		if ok && j.State == scheduler.JobStateDone {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("job did not reach done state; state = %v", job.State)
}

func TestSubmit_JobFails(t *testing.T) {
	s := scheduler.New()
	job, err := s.Submit(scheduler.QueueLocalTransform, func(ctx context.Context) error {
		return errors.New("intentional failure")
	})
	if err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		j, ok := s.GetJob(job.ID)
		if ok && (j.State == scheduler.JobStateFailed) {
			if j.Err == nil {
				t.Fatal("expected Err to be set on failed job")
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("job did not reach failed state in time; state = %v", job.State)
}

func TestSubmit_UnknownQueueClass(t *testing.T) {
	s := scheduler.New()
	_, err := s.Submit("not_a_queue", func(ctx context.Context) error { return nil })
	if err == nil {
		t.Fatal("expected error for unknown queue class")
	}
}

// ── WithIDs option ────────────────────────────────────────────────────────────

func TestSubmit_WithIDs(t *testing.T) {
	s := scheduler.New()
	job, err := s.Submit(
		scheduler.QueueLocalTransform,
		func(ctx context.Context) error { return nil },
		scheduler.WithIDs("run-1", "wf-1", "node-1"),
	)
	if err != nil {
		t.Fatal(err)
	}
	if job.RunID != "run-1" {
		t.Fatalf("RunID = %q, want run-1", job.RunID)
	}
	if job.WorkflowID != "wf-1" {
		t.Fatalf("WorkflowID = %q, want wf-1", job.WorkflowID)
	}
	if job.NodeID != "node-1" {
		t.Fatalf("NodeID = %q, want node-1", job.NodeID)
	}
	// ID should be "job_" + runID when RunID is set
	if job.ID != "job_run-1" {
		t.Fatalf("ID = %q, want job_run-1", job.ID)
	}
}

// ── Cancel ────────────────────────────────────────────────────────────────────

func TestCancel_RunningJob(t *testing.T) {
	s := scheduler.New()
	started := make(chan struct{})
	job, err := s.Submit(
		scheduler.QueueLocalTransform,
		func(ctx context.Context) error {
			close(started)
			<-ctx.Done()
			return ctx.Err()
		},
		scheduler.WithIDs("run-cancel", "", ""),
	)
	if err != nil {
		t.Fatal(err)
	}

	// Wait until the job actually starts
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("job did not start in time")
	}

	ok := s.Cancel(job.ID)
	if !ok {
		t.Fatal("expected Cancel to return true for known job")
	}

	// Job should reach cancelled state
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		j, found := s.GetJob(job.ID)
		if found && j.State == scheduler.JobStateCancelled {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("job did not reach cancelled state; state = %v", job.State)
}

func TestCancelByRun(t *testing.T) {
	s := scheduler.New()
	started := make(chan struct{})
	_, err := s.Submit(
		scheduler.QueueLocalTransform,
		func(ctx context.Context) error {
			close(started)
			<-ctx.Done()
			return ctx.Err()
		},
		scheduler.WithIDs("myrun", "", ""),
	)
	if err != nil {
		t.Fatal(err)
	}

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("job did not start")
	}

	ok := s.CancelByRun("myrun")
	if !ok {
		t.Fatal("expected CancelByRun to return true")
	}
}

func TestCancel_UnknownJob(t *testing.T) {
	s := scheduler.New()
	ok := s.Cancel("non_existent_job")
	if ok {
		t.Fatal("expected Cancel to return false for unknown job")
	}
}

// ── GetJob ────────────────────────────────────────────────────────────────────

func TestGetJob_NotFound(t *testing.T) {
	s := scheduler.New()
	_, ok := s.GetJob("does_not_exist")
	if ok {
		t.Fatal("expected false for unknown job")
	}
}

// ── ActiveJobs ────────────────────────────────────────────────────────────────

func TestActiveJobs_ReturnsQueuedAndRunning(t *testing.T) {
	s := scheduler.New()

	barrier := make(chan struct{})
	var submitted sync.WaitGroup
	const n = 2
	submitted.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			s.Submit(scheduler.QueueAnalysis, func(ctx context.Context) error { //nolint:errcheck
				submitted.Done()
				<-barrier
				return nil
			})
		}()
	}

	// Wait until both jobs are registered and running
	submitted.Wait()
	time.Sleep(50 * time.Millisecond)

	active := s.ActiveJobs()
	if len(active) == 0 {
		t.Fatal("expected active jobs while jobs are running")
	}

	close(barrier)
}

// ── OnStateChange callback ────────────────────────────────────────────────────

func TestOnStateChange_CalledOnTransitions(t *testing.T) {
	s := scheduler.New()
	var states []scheduler.JobState
	var mu sync.Mutex
	s.OnStateChange(func(job *scheduler.Job) {
		mu.Lock()
		states = append(states, job.State)
		mu.Unlock()
	})

	done := make(chan struct{})
	_, err := s.Submit(scheduler.QueueLocalTransform, func(ctx context.Context) error {
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// Poll for done state to have been recorded
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		found := false
		for _, st := range states {
			if st == scheduler.JobStateDone {
				found = true
			}
		}
		mu.Unlock()
		if found {
			close(done)
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("OnStateChange was never called with done state")
}

// ── Concurrency ───────────────────────────────────────────────────────────────

func TestConcurrencyLimit_LocalTransform(t *testing.T) {
	// QueueLocalTransform has concurrency = 1, so at most 1 job runs at a time.
	s := scheduler.New()

	var mu sync.Mutex
	maxConcurrent := 0
	running := 0

	const n = 4
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		s.Submit(scheduler.QueueLocalTransform, func(ctx context.Context) error { //nolint:errcheck
			mu.Lock()
			running++
			if running > maxConcurrent {
				maxConcurrent = running
			}
			mu.Unlock()

			time.Sleep(20 * time.Millisecond)

			mu.Lock()
			running--
			mu.Unlock()

			wg.Done()
			return nil
		})
	}

	wg.Wait()
	if maxConcurrent > 1 {
		t.Fatalf("local_transform concurrency exceeded 1, got %d", maxConcurrent)
	}
}

// ── Panic recovery ────────────────────────────────────────────────────────────

func TestSubmit_PanicRecoveredAsFailed(t *testing.T) {
	s := scheduler.New()
	job, err := s.Submit(scheduler.QueueLocalTransform, func(ctx context.Context) error {
		panic("deliberate panic")
	})
	if err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		j, ok := s.GetJob(job.ID)
		if ok && j.State == scheduler.JobStateFailed {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("job that panicked did not reach failed state")
}
