package server

import (
	"context"
	"log"
	"sync"
	"time"

	"refinery/src/backend/automation"
	"refinery/src/backend/domain"
)

// EventAutomationRun is published after every automated attempt.
const EventAutomationRun = "automation.run"

// AutomationRunPayload is the EventAutomationRun payload.
type AutomationRunPayload struct {
	WorkflowID   string                 `json:"workflowId"`
	WorkflowName string                 `json:"workflowName"`
	ProjectID    string                 `json:"projectId,omitempty"`
	Event        domain.AutomationEvent `json:"event"`
}

// automationSettle gives incoming files a chance to finish being copied.
const automationSettle = 3 * time.Second

// RunAutomations polls inboxes until ctx ends, then waits for active checks to
// stop before the caller closes the shared engine and store.
func (s *Server) RunAutomations(ctx context.Context, interval time.Duration) {
	var active sync.WaitGroup
	defer active.Wait()
	s.startAutomationChecks(ctx, time.Now(), &active)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			s.startAutomationChecks(ctx, now, &active)
		}
	}
}

// CheckAutomations performs one poll and waits for the checks it starts.
func (s *Server) CheckAutomations(ctx context.Context, now time.Time) {
	var active sync.WaitGroup
	s.startAutomationChecks(ctx, now, &active)
	active.Wait()
}

func (s *Server) startAutomationChecks(ctx context.Context, now time.Time, active *sync.WaitGroup) {
	ids, err := s.store.ListAutomationIDs(ctx)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("automation: list: %v", err)
		}
		return
	}
	for _, id := range ids {
		if ctx.Err() != nil {
			return
		}
		release, _ := s.automationLocks.tryAcquire(id)
		if release == nil {
			continue
		}
		active.Go(func() {
			defer release()
			if err := s.checkAutomation(ctx, id, now); err != nil {
				log.Printf("automation %s: check: %v", id, err)
			}
		})
	}
}

// checkAutomation reloads settings after acquiring the inbox lock. The list of
// IDs used by the poller may be stale after an edit or deletion.
func (s *Server) checkAutomation(ctx context.Context, id string, now time.Time) error {
	if ctx.Err() != nil {
		return nil
	}
	a, err := s.store.GetAutomation(id)
	if err != nil || a == nil {
		return err
	}
	if err := s.recoverInboxJobs(id, now); err != nil {
		return err
	}
	if !automationDue(a, now) || ctx.Err() != nil {
		return nil
	}
	a.LastCheck = now
	s.processAutomation(ctx, a, now, false)
	return s.store.SaveAutomation(a)
}

func automationDue(a *domain.Automation, now time.Time) bool {
	if !a.Enabled || now.Before(a.LastCheck) {
		return false
	}
	switch a.Trigger {
	case domain.TriggerWatch:
		return true
	case domain.TriggerSchedule:
		sched, err := automation.ParseCron(a.Schedule)
		if err == nil {
			next := sched.Next(a.LastCheck.In(time.Local))
			return !next.IsZero() && !next.After(now)
		}
	}
	return false
}

func (s *Server) recordAutomation(a *domain.Automation, wf *domain.Workflow, ev domain.AutomationEvent) {
	if ev.Status != domain.AutomationSucceeded && ev.Status != "skipped" {
		log.Printf("automation %s: %s %s: %s", a.WorkflowID, ev.Status, ev.File, ev.Message)
	}
	a.History = append([]domain.AutomationEvent{ev}, a.History...)
	if len(a.History) > domain.AutomationHistoryLimit {
		a.History = a.History[:domain.AutomationHistoryLimit]
	}
	payload := AutomationRunPayload{WorkflowID: a.WorkflowID, Event: ev}
	if wf != nil {
		payload.WorkflowName, payload.ProjectID = wf.Name, wf.ProjectID
	}
	// Persist before notifying clients that reload the recent activity.
	if err := s.store.SaveAutomation(a); err != nil {
		log.Printf("automation %s: save activity: %v", a.WorkflowID, err)
	} else if s.hub != nil {
		s.hub.Publish(EventAutomationRun, payload)
	}
}

// processAutomation observes file versions and runs only settled, queued jobs.
// The caller holds the workflow's inbox lock for the duration of the batch.
func (s *Server) processAutomation(ctx context.Context, a *domain.Automation, now time.Time, manual bool) []domain.AutomationEvent {
	var recorded []domain.AutomationEvent
	wf, err := s.store.GetWorkflow(a.WorkflowID)
	record := func(ev domain.AutomationEvent) {
		s.recordAutomation(a, wf, ev)
		recorded = append(recorded, ev)
	}
	if err != nil {
		record(domain.AutomationEvent{At: now, Status: domain.AutomationFailed, Message: "workflow not found"})
		return recorded
	}
	files, err := automation.List(a.Folder, a.Pattern)
	if err != nil {
		message := "cannot read folder: " + err.Error()
		if manual || len(a.History) == 0 || a.History[0].Message != message {
			record(domain.AutomationEvent{At: now, Status: domain.AutomationFailed, Message: message})
		}
		return recorded
	}
	jobs, err := s.observeInboxJobs(a, files, now)
	if err != nil {
		record(domain.AutomationEvent{At: now, Status: domain.AutomationFailed, Message: "cannot queue inbox files: " + err.Error()})
		return recorded
	}
	if len(jobs) == 0 && (a.Trigger == domain.TriggerSchedule || manual) {
		record(domain.AutomationEvent{At: now, Status: "skipped", Message: "no new files ready; recent writes wait until settled"})
	}
	for _, job := range jobs {
		if ctx.Err() != nil {
			break
		}
		ev, err := s.attemptInboxJob(ctx, a, wf, job, now, nil)
		if err != nil {
			record(domain.AutomationEvent{At: now, Status: domain.AutomationFailed, Message: "cannot save inbox job: " + err.Error()})
			break
		}
		record(ev)
		if fresh, err := s.store.GetWorkflow(a.WorkflowID); err == nil {
			wf = fresh // a first run may have captured contracts
		}
	}
	return recorded
}
