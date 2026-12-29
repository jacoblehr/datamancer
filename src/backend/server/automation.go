package server

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"datamancer/src/backend/automation"
	"datamancer/src/backend/domain"
	"datamancer/src/backend/store"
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
		release := s.automationLocks.tryAcquire(id)
		if release == nil {
			continue
		}
		workCtx, finish, err := s.startWorkflowWork(ctx, ctx, id)
		if err != nil {
			release()
			var problem workflowProblem
			if ctx.Err() == nil && !errors.Is(err, store.ErrNotFound) && !(errors.As(err, &problem) && problem.status == http.StatusConflict) {
				log.Printf("automation %s: admit check: %v", id, err)
			}
			continue
		}
		active.Go(func() {
			defer finish()
			defer release()
			if err := s.checkAutomation(workCtx, id, now); err != nil {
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
	return a.Enabled && !now.Before(a.LastCheck)
}

func (s *Server) recordAutomation(a *domain.Automation, wf *domain.Workflow, ev domain.AutomationEvent) {
	if ev.Status != domain.AutomationSucceeded && ev.Status != "skipped" {
		log.Printf("automation %s: %s %s: %s", a.WorkflowID, ev.Status, ev.File, ev.Message)
	}
	if ev.Status == domain.AutomationSucceeded {
		for label, names := range map[string][]string{"left out": ev.LeftOut, "filled empty": ev.FilledEmpty} {
			if len(names) > 0 {
				log.Printf("automation %s: succeeded %s: %s: %s", a.WorkflowID, ev.File, label, strings.Join(names, ", "))
			}
		}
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
	} else {
		s.hub.Publish(EventAutomationRun, payload)
	}
}

// processAutomation observes file versions and runs only settled, queued jobs.
// The caller holds the workflow's inbox lock for the duration of the batch.
func (s *Server) processAutomation(ctx context.Context, a *domain.Automation, now time.Time, manual bool) {
	if ctx.Err() != nil {
		return
	}
	wf, err := s.store.GetWorkflow(a.WorkflowID)
	record := func(ev domain.AutomationEvent) {
		s.recordAutomation(a, wf, ev)
	}
	if err != nil {
		record(domain.AutomationEvent{At: now, Status: domain.AutomationFailed, Message: "workflow not found"})
		return
	}
	files, err := automation.List(a.Folder, a.Pattern)
	if err != nil {
		message := "cannot read folder: " + err.Error()
		if manual || len(a.History) == 0 || a.History[0].Message != message {
			record(domain.AutomationEvent{At: now, Status: domain.AutomationFailed, Message: message})
		}
		return
	}
	jobs, err := s.observeInboxJobs(a, files, now)
	if err != nil {
		record(domain.AutomationEvent{At: now, Status: domain.AutomationFailed, Message: "cannot queue inbox files: " + err.Error()})
		return
	}
	if len(jobs) == 0 && manual {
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
}
