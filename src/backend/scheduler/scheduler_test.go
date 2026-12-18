package scheduler

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type finished struct {
	mu   sync.Mutex
	errs map[string]error
}

func newScheduler() (*Scheduler, *finished) {
	f := &finished{errs: map[string]error{}}
	return New(func(runID string, err error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.errs[runID] = err
	}), f
}

func (f *finished) get(runID string) (error, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	err, ok := f.errs[runID]
	return err, ok
}

func waitStarted(t *testing.T, started <-chan struct{}) {
	t.Helper()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("job did not start within 2s")
	}
}

func TestJobResultReachesWaitAndOnFinish(t *testing.T) {
	s, f := newScheduler()
	want := errors.New("disk full")
	if err := s.Submit(t.Context(), "ok", func(context.Context) error { return nil }).Wait(); err != nil {
		t.Fatalf("Wait = %v", err)
	}
	if err := s.Submit(t.Context(), "bad", func(context.Context) error { return want }).Wait(); !errors.Is(err, want) {
		t.Fatalf("Wait = %v, want %v", err, want)
	}
	// onFinish runs before Wait returns.
	if err, ok := f.get("ok"); !ok || err != nil {
		t.Fatalf("onFinish(ok) = %v, %v", err, ok)
	}
	if err, ok := f.get("bad"); !ok || !errors.Is(err, want) {
		t.Fatalf("onFinish(bad) = %v, %v", err, ok)
	}
}

func TestCancelRunningJob(t *testing.T) {
	s, f := newScheduler()
	started := make(chan struct{})
	job := s.Submit(t.Context(), "run-1", func(ctx context.Context) error {
		close(started)
		<-ctx.Done()
		return errors.New("interrupted") // reported as the cancellation
	})
	waitStarted(t, started)
	done := s.Cancel("run-1")
	if done == nil {
		t.Fatal("Cancel missed a running job")
	}
	waitStarted(t, done)
	if err := job.Wait(); !errors.Is(err, context.Canceled) {
		t.Fatalf("Wait = %v, want context.Canceled", err)
	}
	if err, _ := f.get("run-1"); !errors.Is(err, context.Canceled) {
		t.Fatalf("onFinish = %v, want context.Canceled", err)
	}
	if s.Cancel("run-1") != nil {
		t.Fatal("Cancel found a finished job")
	}
}

// A job cancelled while queued still calls its work function, at once and
// with the ended context, so the function alone records every outcome.
func TestCancelledQueuedJobRunsWithEndedContextWithoutTheSlot(t *testing.T) {
	s, _ := newScheduler()
	started := make(chan struct{})
	release := make(chan struct{})
	blocker := s.Submit(t.Context(), "blocker", func(context.Context) error {
		close(started)
		<-release
		return nil
	})
	waitStarted(t, started)

	ctx, cancel := context.WithCancel(t.Context())
	var sawCancelled atomic.Bool
	queued := s.Submit(ctx, "queued", func(ctx context.Context) error {
		sawCancelled.Store(ctx.Err() != nil)
		return ctx.Err()
	})
	cancel()
	if err := queued.Wait(); !errors.Is(err, context.Canceled) {
		t.Fatalf("queued Wait = %v, want context.Canceled", err)
	}
	if !sawCancelled.Load() {
		t.Fatal("queued job's work function did not see its cancelled context")
	}
	close(release)
	if err := blocker.Wait(); err != nil {
		t.Fatal(err)
	}
}

func TestJobsRunOneAtATime(t *testing.T) {
	s, _ := newScheduler()
	var running, peak atomic.Int32
	jobs := make([]*Job, 5)
	for i := range jobs {
		jobs[i] = s.Submit(t.Context(), string(rune('a'+i)), func(context.Context) error {
			n := running.Add(1)
			for {
				p := peak.Load()
				if n <= p || peak.CompareAndSwap(p, n) {
					break
				}
			}
			time.Sleep(5 * time.Millisecond)
			running.Add(-1)
			return nil
		})
	}
	s.Wait()
	if got := peak.Load(); got != 1 {
		t.Fatalf("peak concurrency = %d, want 1", got)
	}
}

func TestCloseCancelsAndWaitsForEveryJob(t *testing.T) {
	s, _ := newScheduler()
	started := make(chan struct{})
	var stopped atomic.Bool
	running := s.Submit(t.Context(), "running", func(ctx context.Context) error {
		close(started)
		<-ctx.Done()
		stopped.Store(true)
		return ctx.Err()
	})
	waitStarted(t, started)
	queued := s.Submit(t.Context(), "queued", func(ctx context.Context) error { return ctx.Err() })
	s.Close()
	if !stopped.Load() {
		t.Fatal("Close returned before the running job stopped")
	}
	for _, job := range []*Job{running, queued} {
		if err := job.Wait(); !errors.Is(err, context.Canceled) {
			t.Fatalf("Wait = %v, want context.Canceled", err)
		}
	}
}
