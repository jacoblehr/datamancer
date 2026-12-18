// Package scheduler runs workflow runs in the background, one at a time: every
// run shares the single DuckDB engine and its memory budget, so runs queue
// rather than compete.
package scheduler

import (
	"context"
	"sync"
)

// Job is a submitted run.
type Job struct {
	done   chan struct{}
	cancel context.CancelFunc
	err    error // written before done is closed
}

// Wait blocks until the job has finished and returns its result: the work
// function's error, or the context error when the job was cancelled. A
// running job must return before Wait does, even after cancellation.
func (j *Job) Wait() error {
	<-j.done
	return j.err
}

// Scheduler executes submitted jobs one at a time.
type Scheduler struct {
	slot     chan struct{}
	onFinish func(runID string, err error)
	running  sync.WaitGroup

	mu   sync.Mutex
	jobs map[string]*Job // queued or running jobs by run ID
}

// New returns a Scheduler that reports every finished job to onFinish (with a
// nil error on success) before the job's Wait returns.
func New(onFinish func(runID string, err error)) *Scheduler {
	return &Scheduler{
		slot:     make(chan struct{}, 1),
		onFinish: onFinish,
		jobs:     make(map[string]*Job),
	}
}

// Submit queues fn for runID and returns immediately. fn's context ends when
// ctx does or the run is cancelled. fn runs exactly once: when the slot is
// free, or at once with its ended context if cancelled while queued, so fn
// alone records every outcome of the run.
func (s *Scheduler) Submit(ctx context.Context, runID string, fn func(context.Context) error) *Job {
	ctx, cancel := context.WithCancel(ctx)
	job := &Job{done: make(chan struct{}), cancel: cancel}
	s.mu.Lock()
	s.jobs[runID] = job
	s.mu.Unlock()
	s.running.Add(1)
	go func() {
		defer s.running.Done()
		defer close(job.done)
		defer s.forget(runID, job)
		job.err = s.execute(ctx, fn)
		s.onFinish(runID, job.err)
	}()
	return job
}

// execute runs fn once it holds the run slot or its context has ended.
func (s *Scheduler) execute(ctx context.Context, fn func(context.Context) error) error {
	select {
	case s.slot <- struct{}{}:
		defer func() { <-s.slot }()
	case <-ctx.Done():
	}
	err := fn(ctx)
	if err != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func (s *Scheduler) forget(runID string, job *Job) {
	job.cancel()
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.jobs, runID)
}

// Cancel requests cancellation and returns a channel that closes when the
// worker has finished. A nil channel means there was no job to cancel.
func (s *Scheduler) Cancel(runID string) <-chan struct{} {
	s.mu.Lock()
	job := s.jobs[runID]
	s.mu.Unlock()
	if job == nil {
		return nil
	}
	job.cancel()
	return job.done
}

// Wait blocks until every submitted job has finished.
func (s *Scheduler) Wait() {
	s.running.Wait()
}

// Close cancels every queued and running job and waits for them to finish.
func (s *Scheduler) Close() {
	s.mu.Lock()
	for _, job := range s.jobs {
		job.cancel()
	}
	s.mu.Unlock()
	s.Wait()
}
