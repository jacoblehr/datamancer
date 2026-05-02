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

	fn     func(ctx context.Context) error
	cancel context.CancelFunc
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
	s.onStateChange = fn
}

// Submit enqueues a job and returns immediately.
// fn is the work function; it receives a context that is cancelled if the job is cancelled.
func (s *Scheduler) Submit(class QueueClass, fn func(ctx context.Context) error, opts ...JobOption) (*Job, error) {
	q, ok := s.queues[class]
	if !ok {
		return nil, fmt.Errorf("scheduler: unknown queue class %q", class)
	}
	job := &Job{
		ID:       fmt.Sprintf("job_%d", time.Now().UnixNano()),
		Class:    class,
		State:    JobStateQueued,
		QueuedAt: time.Now(),
		fn:       fn,
	}
	for _, opt := range opts {
		opt(job)
	}
	if job.RunID != "" {
		job.ID = "job_" + job.RunID
	}

	s.mu.Lock()
	s.jobs[job.ID] = job
	s.mu.Unlock()

	q.submit(job, s.runJob)
	return job, nil
}

// Cancel requests cancellation of a running job by its ID.
func (s *Scheduler) Cancel(jobID string) bool {
	s.mu.RLock()
	job, ok := s.jobs[jobID]
	s.mu.RUnlock()
	if !ok {
		return false
	}
	if job.cancel != nil {
		job.cancel()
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
	return j, ok
}

// ActiveJobs returns all non-terminal jobs.
func (s *Scheduler) ActiveJobs() []*Job {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var result []*Job
	for _, j := range s.jobs {
		if j.State == JobStateQueued || j.State == JobStateRunning {
			result = append(result, j)
		}
	}
	return result
}

// runJob executes a job, managing state transitions.
func (s *Scheduler) runJob(j *Job) {
	ctx, cancel := context.WithCancel(context.Background())
	j.cancel = cancel
	defer cancel()

	now := time.Now()
	j.StartedAt = &now
	j.State = JobStateRunning
	s.onStateChange(j)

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
	j.FinishedAt = &finish

	if ctx.Err() == context.Canceled && err != nil {
		j.State = JobStateCancelled
	} else if err != nil {
		j.State = JobStateFailed
		j.Err = err
	} else {
		j.State = JobStateDone
	}
	s.onStateChange(j)

	// Remove terminal jobs from the map after a TTL so the map stays bounded.
	go func(id string) {
		time.Sleep(5 * time.Minute)
		s.mu.Lock()
		delete(s.jobs, id)
		s.mu.Unlock()
	}(j.ID)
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
		q.sem <- struct{}{}        // acquire slot
		defer func() { <-q.sem }() // release slot
		run(j)
	}()
}
