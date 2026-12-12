// Package scheduler implements the async job queue for workflow execution.
//
// Queue classes (per technical spec §9):
//   - interactive_preview  (concurrency: 2)
//   - local_transform      (concurrency: 1 — single DuckDB writer)
//   - analysis             (concurrency: 2)
//   - visual               (concurrency: 2)
//   - export               (concurrency: 1)
//
// Each Job progresses through the states: QUEUED → RUNNING → DONE/FAILED/CANCELLED.
package scheduler

import (
	"context"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"
)

// QueueClass identifies which execution lane a job belongs to.
type QueueClass string

const (
	QueueInteractivePreview QueueClass = "interactive_preview"
	QueueLocalTransform     QueueClass = "local_transform"
	QueueAnalysis           QueueClass = "analysis"
	QueueVisual             QueueClass = "visual"
	QueueExport             QueueClass = "export"
)

// JobState is the lifecycle state of a queued job.
type JobState string

const (
	JobStateQueued    JobState = "queued"
	JobStateRunning   JobState = "running"
	JobStateDone      JobState = "done"
	JobStateFailed    JobState = "failed"
	JobStateCancelled JobState = "cancelled"
)

// Job is an executable unit of work.
type Job struct {
	ID         string
	Class      QueueClass
	RunID      string // associated Run ID
	WorkflowID string
	NodeID     string
	State      JobState
	Err        error
	QueuedAt   time.Time
	StartedAt  *time.Time
	FinishedAt *time.Time

	ctx        context.Context
	fn         func(ctx context.Context) error
	cancel     context.CancelFunc
	completion *jobCompletion
}

type jobCompletion struct {
	done chan struct{}
	err  error // written before done is closed
}

// Wait returns the terminal result of a job returned by Submit or SubmitContext.
// A running job must finish before Wait returns, even after cancellation.
func (j *Job) Wait() error {
	<-j.completion.done
	return j.completion.err
}

func (j *Job) snapshot() *Job {
	if j == nil {
		return nil
	}
	cp := *j
	if j.StartedAt != nil {
		startedAt := *j.StartedAt
		cp.StartedAt = &startedAt
	}
	if j.FinishedAt != nil {
		finishedAt := *j.FinishedAt
		cp.FinishedAt = &finishedAt
	}
	cp.fn = nil
	cp.cancel = nil
	cp.ctx = nil
	return &cp
}

// JobOption configures a job.
type JobOption func(*Job)

// WithIDs attaches run/workflow/node IDs to the job.
func WithIDs(runID, workflowID, nodeID string) JobOption {
	return func(j *Job) {
		j.RunID = runID
		j.WorkflowID = workflowID
		j.NodeID = nodeID
	}
}

// jobSequence numbers jobs that have no run ID. A clock is not unique enough:
// coarse timers (Windows) can return the same nanosecond twice.
var jobSequence atomic.Uint64

// Scheduler manages named job queues with per-queue concurrency limits.
type Scheduler struct {
	mu     sync.RWMutex
	queues map[QueueClass]*queue
	jobs   map[string]*Job // runID → Job

	onStateChange func(job *Job)
}

// New creates a Scheduler with the default concurrency settings from the spec.
func New() *Scheduler {
	s := &Scheduler{
		queues:        make(map[QueueClass]*queue),
		jobs:          make(map[string]*Job),
		onStateChange: func(*Job) {},
	}
	// Concurrency as per spec §9
	s.queues[QueueInteractivePreview] = newQueue(QueueInteractivePreview, 2)
	s.queues[QueueLocalTransform] = newQueue(QueueLocalTransform, 1)
	s.queues[QueueAnalysis] = newQueue(QueueAnalysis, 2)
	s.queues[QueueVisual] = newQueue(QueueVisual, 2)
	s.queues[QueueExport] = newQueue(QueueExport, 1)
	return s
}

// OnStateChange registers a callback invoked whenever a job changes state.
// Used to publish WebSocket events from the server layer.
func (s *Scheduler) OnStateChange(fn func(job *Job)) {
	if fn == nil {
		fn = func(*Job) {}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onStateChange = fn
}

// Submit enqueues a job and returns immediately.
// fn is the work function; it receives a context that is cancelled if the job is cancelled.
func (s *Scheduler) Submit(class QueueClass, fn func(ctx context.Context) error, opts ...JobOption) (*Job, error) {
	return s.SubmitContext(context.Background(), class, fn, opts...)
}

// SubmitContext enqueues a job whose lifetime is tied to ctx, including time spent queued.
func (s *Scheduler) SubmitContext(ctx context.Context, class QueueClass, fn func(ctx context.Context) error, opts ...JobOption) (*Job, error) {
	q, ok := s.queues[class]
	if !ok {
		return nil, fmt.Errorf("scheduler: unknown queue class %q", class)
	}
	ctx, cancel := context.WithCancel(ctx)
	job := &Job{
		ID:         fmt.Sprintf("job_%d", jobSequence.Add(1)),
		Class:      class,
		State:      JobStateQueued,
		QueuedAt:   time.Now(),
		ctx:        ctx,
		fn:         fn,
		cancel:     cancel,
		completion: &jobCompletion{done: make(chan struct{})},
	}
	for _, opt := range opts {
		opt(job)
	}
	if job.RunID != "" {
		job.ID = "job_" + job.RunID
	}

	s.mu.Lock()
	s.jobs[job.ID] = job
	snapshot := job.snapshot()
	s.mu.Unlock()

	q.submit(job, s.runJob)
	return snapshot, nil
}

// Cancel requests cancellation of a queued or running job by its ID.
func (s *Scheduler) Cancel(jobID string) bool {
	s.mu.RLock()
	job, ok := s.jobs[jobID]
	var cancel context.CancelFunc
	if ok {
		cancel = job.cancel
	}
	s.mu.RUnlock()
	if !ok {
		return false
	}
	if cancel != nil {
		cancel()
	}
	return true
}

// CancelByRun cancels a job by its run ID.
func (s *Scheduler) CancelByRun(runID string) bool {
	return s.Cancel("job_" + runID)
}

// GetJob returns a job by ID.
func (s *Scheduler) GetJob(jobID string) (*Job, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	j, ok := s.jobs[jobID]
	if !ok {
		return nil, false
	}
	return j.snapshot(), true
}

// ActiveJobs returns all non-terminal jobs.
func (s *Scheduler) ActiveJobs() []*Job {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var result []*Job
	for _, j := range s.jobs {
		if j.State == JobStateQueued || j.State == JobStateRunning {
			result = append(result, j.snapshot())
		}
	}
	return result
}

func (s *Scheduler) transitionJob(j *Job, update func()) {
	s.mu.Lock()
	update()
	if j.FinishedAt != nil {
		// Terminal jobs stay visible briefly, but should not retain a request
		// context or the work function's captured data.
		j.ctx, j.cancel, j.fn = nil, nil, nil
	}
	snapshot := j.snapshot()
	onStateChange := s.onStateChange
	s.mu.Unlock()

	onStateChange(snapshot)
}

// runJob executes a job, managing state transitions.
func (s *Scheduler) runJob(j *Job) {
	ctx := j.ctx
	defer close(j.completion.done)
	defer j.cancel()
	defer s.scheduleCleanup(j.ID)

	if err := ctx.Err(); err != nil {
		j.completion.err = err
		finish := time.Now()
		s.transitionJob(j, func() {
			j.FinishedAt = &finish
			j.State = JobStateCancelled
		})
		return
	}

	now := time.Now()
	s.transitionJob(j, func() {
		j.StartedAt = &now
		j.State = JobStateRunning
	})

	err := func() (err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("panic: %v", r)
				log.Printf("scheduler: job %s panicked: %v", j.ID, r)
			}
		}()
		return j.fn(ctx)
	}()

	finish := time.Now()
	j.completion.err = err
	s.transitionJob(j, func() {
		j.FinishedAt = &finish
		if ctx.Err() != nil && err != nil {
			j.State = JobStateCancelled
			j.completion.err = ctx.Err()
		} else if err != nil {
			j.State = JobStateFailed
			j.Err = err
		} else {
			j.State = JobStateDone
		}
	})
}

// jobRetention is how long a finished job stays queryable.
const jobRetention = 5 * time.Minute

// scheduleCleanup forgets a finished job after jobRetention. A timer, not a
// sleeping goroutine, so retained jobs cost no goroutines.
func (s *Scheduler) scheduleCleanup(id string) {
	time.AfterFunc(jobRetention, func() {
		s.mu.Lock()
		delete(s.jobs, id)
		s.mu.Unlock()
	})
}

// ── queue ─────────────────────────────────────────────────────────────────────

type queue struct {
	class       QueueClass
	concurrency int
	sem         chan struct{}
}

func newQueue(class QueueClass, concurrency int) *queue {
	return &queue{
		class:       class,
		concurrency: concurrency,
		sem:         make(chan struct{}, concurrency),
	}
}

// submit dispatches fn in a goroutine, respecting the concurrency semaphore.
func (q *queue) submit(j *Job, run func(*Job)) {
	go func() {
		select {
		case q.sem <- struct{}{}:
			defer func() { <-q.sem }()
		case <-j.ctx.Done():
			// run records cancellation without invoking the work function.
		}
		run(j)
	}()
}
