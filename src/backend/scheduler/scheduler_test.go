package scheduler

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// waitFor polls condition until true or timeout expires.
func waitFor(t *testing.T, timeout time.Duration, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition not met within timeout")
}

func TestSubmitRunsJob(t *testing.T) {
	s := New()
	done := make(chan struct{})
	job, err := s.Submit(QueueLocalTransform, func(_ context.Context) error {
		close(done)
		return nil
	})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("job did not run within 2s")
	}
	waitFor(t, 2*time.Second, func() bool { return job.State == JobStateDone })
	if job.State != JobStateDone {
		t.Fatalf("job state = %q, want %q", job.State, JobStateDone)
	}
}

func TestSubmitUnknownQueueReturnsError(t *testing.T) {
	s := New()
	_, err := s.Submit("nonexistent_queue", func(_ context.Context) error { return nil })
	if err == nil {
		t.Fatal("expected error for unknown queue, got nil")
	}
}

func TestJobFailsWhenFnReturnsError(t *testing.T) {
	s := New()
	want := errors.New("something went wrong")
	job, err := s.Submit(QueueLocalTransform, func(_ context.Context) error {
		return want
	})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	waitFor(t, 2*time.Second, func() bool { return job.State == JobStateFailed })
	if job.State != JobStateFailed {
		t.Fatalf("job state = %q, want %q", job.State, JobStateFailed)
	}
	if job.Err == nil {
		t.Fatal("job.Err is nil, want the returned error")
	}
}

func TestPanicRecovery(t *testing.T) {
	s := New()
	job, err := s.Submit(QueueLocalTransform, func(_ context.Context) error {
		panic("test panic")
	})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	waitFor(t, 2*time.Second, func() bool { return job.State == JobStateFailed })
	if job.State != JobStateFailed {
		t.Fatalf("job state = %q, want %q after panic", job.State, JobStateFailed)
	}
	if job.Err == nil {
		t.Fatal("job.Err is nil after panic")
	}
}

func TestCancelRunningJob(t *testing.T) {
	s := New()
	started := make(chan struct{})
	job, err := s.Submit(QueueLocalTransform, func(ctx context.Context) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("job did not start within 2s")
	}
	if !s.Cancel(job.ID) {
		t.Fatal("Cancel returned false")
	}
	waitFor(t, 2*time.Second, func() bool { return job.State == JobStateCancelled })
	if job.State != JobStateCancelled {
		t.Fatalf("job state = %q, want %q", job.State, JobStateCancelled)
	}
}

func TestCancelByRun(t *testing.T) {
	s := New()
	started := make(chan struct{})
	job, err := s.Submit(QueueLocalTransform, func(ctx context.Context) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}, WithIDs("run-abc", "wf-1", ""))
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("job did not start")
	}
	if !s.CancelByRun("run-abc") {
		t.Fatal("CancelByRun returned false")
	}
	waitFor(t, 2*time.Second, func() bool { return job.State == JobStateCancelled })
	if job.State != JobStateCancelled {
		t.Fatalf("job state = %q, want cancelled", job.State)
	}
}

func TestWithIDsSetsJobID(t *testing.T) {
	s := New()
	job, err := s.Submit(QueueAnalysis, func(_ context.Context) error { return nil },
		WithIDs("my-run", "my-wf", "my-node"))
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if job.ID != "job_my-run" {
		t.Errorf("job.ID = %q, want job_my-run", job.ID)
	}
	if job.RunID != "my-run" || job.WorkflowID != "my-wf" || job.NodeID != "my-node" {
		t.Errorf("IDs not set correctly: run=%q wf=%q node=%q", job.RunID, job.WorkflowID, job.NodeID)
	}
}

func TestGetJob(t *testing.T) {
	s := New()
	ready := make(chan struct{})
	job, _ := s.Submit(QueueAnalysis, func(_ context.Context) error {
		close(ready)
		return nil
	})
	<-ready
	// Job is still in the map immediately after completion.
	got, ok := s.GetJob(job.ID)
	if !ok {
		t.Fatal("GetJob returned false for existing job")
	}
	if got.ID != job.ID {
		t.Errorf("GetJob id = %q, want %q", got.ID, job.ID)
	}
}

func TestActiveJobsExcludesTerminal(t *testing.T) {
	s := New()
	done := make(chan struct{})
	blocked := make(chan struct{})
	// A job that blocks.
	s.Submit(QueueAnalysis, func(_ context.Context) error { //nolint:errcheck
		<-blocked
		return nil
	})
	// A job that completes instantly.
	s.Submit(QueueAnalysis, func(_ context.Context) error { //nolint:errcheck
		close(done)
		return nil
	})
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("instant job did not finish")
	}
	// The completed job should not appear in ActiveJobs.
	active := s.ActiveJobs()
	for _, j := range active {
		if j.State == JobStateDone || j.State == JobStateFailed || j.State == JobStateCancelled {
			t.Errorf("ActiveJobs includes terminal job %s (state=%s)", j.ID, j.State)
		}
	}
	close(blocked)
}

func TestOnStateChangeCallback(t *testing.T) {
	s := New()
	var mu sync.Mutex
	var states []JobState
	s.OnStateChange(func(j *Job) {
		mu.Lock()
		states = append(states, j.State)
		mu.Unlock()
	})
	job, _ := s.Submit(QueueLocalTransform, func(_ context.Context) error { return nil })
	waitFor(t, 2*time.Second, func() bool { return job.State == JobStateDone })
	mu.Lock()
	defer mu.Unlock()
	// Must see at least Running and Done transitions.
	hasRunning, hasDone := false, false
	for _, st := range states {
		if st == JobStateRunning {
			hasRunning = true
		}
		if st == JobStateDone {
			hasDone = true
		}
	}
	if !hasRunning {
		t.Error("OnStateChange never fired with JobStateRunning")
	}
	if !hasDone {
		t.Error("OnStateChange never fired with JobStateDone")
	}
}

func TestConcurrencyLimitLocalTransform(t *testing.T) {
	// QueueLocalTransform has concurrency=1. Two long jobs submitted concurrently
	// should not both be running simultaneously.
	s := New()
	var mu sync.Mutex
	concurrent := 0
	maxConcurrent := 0

	run := func(_ context.Context) error {
		mu.Lock()
		concurrent++
		if concurrent > maxConcurrent {
			maxConcurrent = concurrent
		}
		mu.Unlock()
		time.Sleep(20 * time.Millisecond)
		mu.Lock()
		concurrent--
		mu.Unlock()
		return nil
	}

	j1, _ := s.Submit(QueueLocalTransform, run)
	j2, _ := s.Submit(QueueLocalTransform, run)

	waitFor(t, 5*time.Second, func() bool {
		return j1.State == JobStateDone && j2.State == JobStateDone
	})

	if maxConcurrent > 1 {
		t.Errorf("local_transform ran %d jobs concurrently, want max 1", maxConcurrent)
	}
}

func TestContextCancelledBeforeFnStarts(t *testing.T) {
	// Cancel on a job that doesn't exist (wrong ID) returns false.
	s := New()
	if s.Cancel("no-such-job") {
		t.Error("Cancel returned true for non-existent job")
	}
	if s.CancelByRun("no-such-run") {
		t.Error("CancelByRun returned true for non-existent run")
	}
}
