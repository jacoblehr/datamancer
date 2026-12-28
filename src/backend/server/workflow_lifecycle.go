package server

import (
	"context"
	"net/http"
	"sync"
)

const workflowWorkLimit = 256

// workflowLifecycle tracks top-level runs and inbox operations until all their
// writes finish. An inbox operation owns its scheduled runs through publication.
type workflowLifecycle struct {
	mu       sync.Mutex
	active   map[*workflowWork]struct{}
	deleting *deletionScope
	closed   bool
}

type workflowWork struct {
	workflowID string
	projectID  string
	cancel     context.CancelFunc
	done       chan struct{}
}

type deletionScope struct {
	id      string
	project bool
}

func (scope deletionScope) contains(work *workflowWork) bool {
	if scope.project {
		return scope.id == work.projectID
	}
	return scope.id == work.workflowID
}

func (s *Server) startWorkflowWork(admission, parent context.Context, id string) (context.Context, func(), error) {
	lifecycle := &s.workflowLifecycle
	lifecycle.mu.Lock()
	defer lifecycle.mu.Unlock()
	if lifecycle.closed {
		return nil, nil, workflowProblem{http.StatusServiceUnavailable, "server is shutting down"}
	}
	// Check the current parent under the admission lock, not the workflow
	// snapshot a caller may have loaded before deletion began.
	projectID, err := s.store.WorkflowProjectID(admission, id)
	if err != nil {
		return nil, nil, err
	}
	work := &workflowWork{workflowID: id, projectID: projectID, done: make(chan struct{})}
	if lifecycle.deleting != nil && lifecycle.deleting.contains(work) {
		return nil, nil, workflowProblem{http.StatusConflict, "workflow or project deletion is in progress"}
	}
	if len(lifecycle.active) >= workflowWorkLimit {
		return nil, nil, workflowProblem{http.StatusServiceUnavailable, "active workflow work limit (256) reached; try again later"}
	}
	ctx, cancel := context.WithCancel(parent)
	work.cancel = cancel
	if lifecycle.active == nil {
		lifecycle.active = make(map[*workflowWork]struct{})
	}
	lifecycle.active[work] = struct{}{}
	return ctx, func() {
		cancel()
		lifecycle.mu.Lock()
		defer lifecycle.mu.Unlock()
		delete(lifecycle.active, work)
		close(work.done)
	}, nil
}

func (s *Server) deleteWhenQuiet(ctx context.Context, scope deletionScope, remove func() error) error {
	lifecycle := &s.workflowLifecycle
	lifecycle.mu.Lock()
	if lifecycle.deleting != nil {
		lifecycle.mu.Unlock()
		return workflowProblem{http.StatusConflict, "another workflow or project deletion is in progress; try again later"}
	}
	lifecycle.deleting = &scope
	draining := lifecycle.cancelWork(&scope)
	lifecycle.mu.Unlock()
	defer func() {
		lifecycle.mu.Lock()
		defer lifecycle.mu.Unlock()
		lifecycle.deleting = nil
	}()
	// Do not hold the admission lock or a database transaction while draining.
	// If the request expires, leave the records intact and allow a later retry.
	for _, done := range draining {
		select {
		case <-done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return remove()
}

// cancelWork is called with mu held. A nil scope cancels all active work.
func (lifecycle *workflowLifecycle) cancelWork(scope *deletionScope) []<-chan struct{} {
	var draining []<-chan struct{}
	for work := range lifecycle.active {
		if scope == nil || scope.contains(work) {
			work.cancel()
			draining = append(draining, work.done)
		}
	}
	return draining
}

func (lifecycle *workflowLifecycle) close() {
	lifecycle.mu.Lock()
	lifecycle.closed = true
	draining := lifecycle.cancelWork(nil)
	lifecycle.mu.Unlock()
	for _, done := range draining {
		<-done
	}
}
