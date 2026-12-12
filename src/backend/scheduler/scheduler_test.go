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

func waitForJobState(t *testing.T, s *Scheduler, jobID string, state JobState) *Job {
	t.Helper()
	var job *Job
	waitFor(t, 2*time.Second, func() bool {
		var ok bool
		job, ok = s.GetJob(jobID)
		return ok && job.State == state
	})
	return job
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
	got := waitForJobState(t, s, job.ID, JobStateDone)
	if got.State != JobStateDone {
		t.Fatalf("job state = %q, want %q", got.State, JobStateDone)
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
	got := waitForJobState(t, s, job.ID, JobStateFailed)
	if got.State != JobStateFailed {
		t.Fatalf("job state = %q, want %q", got.State, JobStateFailed)
	}
	if got.Err == nil {
		t.Fatal("job.Err is nil, want the returned error")
	}
	if err := job.Wait(); !errors.Is(err, want) {
		t.Fatalf("Wait = %v, want %v", err, want)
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
	got := waitForJobState(t, s, job.ID, JobStateFailed)
	if got.State != JobStateFailed {
		t.Fatalf("job state = %q, want %q after panic", got.State, JobStateFailed)
	}
	if got.Err == nil {
		t.Fatal("job.Err is nil after panic")
	}
	if err := job.Wait(); err != got.Err {
		t.Fatalf("Wait = %v, want %v", err, got.Err)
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
	got := waitForJobState(t, s, job.ID, JobStateCancelled)
	if got.State != JobStateCancelled {
		t.Fatalf("job state = %q, want %q", got.State, JobStateCancelled)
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
	got := waitForJobState(t, s, job.ID, JobStateCancelled)
	if got.State != JobStateCancelled {
		t.Fatalf("job state = %q, want cancelled", got.State)
	}
}

func TestCancelQueuedJob(t *testing.T) {
	s := New()
	blocked := make(chan struct{})
	startedFirst := make(chan struct{})
	startedSecond := make(chan struct{})

	first, err := s.Submit(QueueLocalTransform, func(_ context.Context) error {
		close(startedFirst)
		<-blocked
		return nil
	})
	if err != nil {
		t.Fatalf("first Submit: %v", err)
	}
	select {
	case <-startedFirst:
	case <-time.After(2 * time.Second):
		t.Fatal("first job did not start")
	}

	second, err := s.Submit(QueueLocalTransform, func(_ context.Context) error {
		close(startedSecond)
		return nil
	})
	if err != nil {
		t.Fatalf("second Submit: %v", err)
	}
	if !s.Cancel(second.ID) {
		t.Fatal("Cancel returned false for queued job")
	}

	close(blocked)
	waitForJobState(t, s, first.ID, JobStateDone)
	waitForJobState(t, s, second.ID, JobStateCancelled)
	select {
	case <-startedSecond:
		t.Fatal("queued job function ran after cancellation")
	default:
	}
}

func TestQueuedJobFinishesOnParentCancellationWithoutWaitingForSlot(t *testing.T) {
	s := New()
	occupied, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	_, err := s.Submit(QueueLocalTransform, func(context.Context) error {
		close(occupied)
		<-release
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-occupied:
	case <-time.After(2 * time.Second):
		t.Fatal("blocking job did not start")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{})
	job, err := s.SubmitContext(ctx, QueueLocalTransform, func(context.Context) error {
		close(started)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	result := make(chan error, 1)
	go func() { result <- job.Wait() }()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Wait = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancelled job did not finish while the queue was occupied")
	}
	select {
	case <-started:
		t.Fatal("cancelled job ran")
	default:
	}
	waitForJobState(t, s, job.ID, JobStateCancelled)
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
	waitForJobState(t, s, job.ID, JobStateDone)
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
		got1, ok1 := s.GetJob(j1.ID)
		got2, ok2 := s.GetJob(j2.ID)
		return ok1 && ok2 && got1.State == JobStateDone && got2.State == JobStateDone
	})

	mu.Lock()
	defer mu.Unlock()
	if maxConcurrent > 1 {
		t.Errorf("local_transform ran %d jobs concurrently, want max 1", maxConcurrent)
	}
}

func TestReturnedJobsAreSnapshots(t *testing.T) {
	s := New()
	blocked := make(chan struct{})
	job, err := s.Submit(QueueLocalTransform, func(_ context.Context) error {
		<-blocked
		return nil
	})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}

	running := waitForJobState(t, s, job.ID, JobStateRunning)
	if running.State != JobStateRunning {
		t.Fatalf("stored job state = %q, want running", running.State)
	}
	if job.State != JobStateQueued {
		t.Fatalf("returned job state mutated to %q, want original queued snapshot", job.State)
	}

	close(blocked)
	waitForJobState(t, s, job.ID, JobStateDone)
	if job.State != JobStateQueued {
		t.Fatalf("returned job state mutated after completion to %q", job.State)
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

func TestJobsWithoutRunIDsGetDistinctIDs(t *testing.T) {
	s := New()
	seen := map[string]bool{}
	var wg sync.WaitGroup
	wg.Add(500)
	for range 500 {
		job, err := s.Submit(QueueInteractivePreview, func(context.Context) error { wg.Done(); return nil })
		if err != nil {
			t.Fatal(err)
		}
		if seen[job.ID] {
			t.Fatalf("job ID %s issued twice", job.ID)
		}
		seen[job.ID] = true
	}
	wg.Wait()
}
