package server

import "sync"

// automationLocks serializes writers to each workflow's inbox. It only keeps
// entries for workflows with an active operation, including during execution
// and export, so a live attempt cannot be mistaken for an interrupted one.
type automationLocks struct {
	mu   sync.Mutex
	busy map[string]struct{}
}

func (l *automationLocks) isBusy(id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	_, active := l.busy[id]
	return active
}

// tryAcquire returns a release function, or nil if the inbox is already owned.
func (l *automationLocks) tryAcquire(id string) func() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, active := l.busy[id]; active {
		return nil
	}
	if l.busy == nil {
		l.busy = make(map[string]struct{})
	}
	l.busy[id] = struct{}{}
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		delete(l.busy, id)
	}
}
