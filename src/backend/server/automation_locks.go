package server

import (
	"context"
	"sync"
)

// automationLocks serializes writers to each workflow's inbox. It only keeps
// entries for workflows with an active operation, including during execution
// and export, so a live attempt cannot be mistaken for an interrupted one.
type automationLocks struct {
	mu   sync.Mutex
	busy map[string]chan struct{}
}

// tryAcquire returns a release function, or the channel closed by the current
// owner when it finishes. The background poller never waits for a busy inbox.
func (l *automationLocks) tryAcquire(id string) (release func(), done <-chan struct{}) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if active := l.busy[id]; active != nil {
		return nil, active
	}
	if l.busy == nil {
		l.busy = make(map[string]chan struct{})
	}
	active := make(chan struct{})
	l.busy[id] = active
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		delete(l.busy, id)
		close(active)
	}, nil
}

func (l *automationLocks) acquire(ctx context.Context, id string) func() {
	for ctx.Err() == nil {
		release, done := l.tryAcquire(id)
		if release != nil {
			return release
		}
		select {
		case <-ctx.Done():
			return nil
		case <-done:
		}
	}
	return nil
}
