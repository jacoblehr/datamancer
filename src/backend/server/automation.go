package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"refinery/src/backend/automation"
	"refinery/src/backend/domain"
	"refinery/src/backend/scheduler"
	"refinery/src/backend/workflow"

	"github.com/google/uuid"
)

// ── Watched folders and schedules (F-3, F-4) ─────────────────────────────────
//
// Each workflow can have one automation: a folder whose new files are run
// through the workflow as soon as they arrive, or at scheduled times. The
// loop lives in the backend, which the desktop shell keeps running (and
// restarts) for as long as the app is open.

// EventAutomationRun is published after every automated attempt.
const EventAutomationRun = "automation.run"

// AutomationRunPayload is the EventAutomationRun payload.
type AutomationRunPayload struct {
	WorkflowID   string                 `json:"workflowId"`
	WorkflowName string                 `json:"workflowName"`
	ProjectID    string                 `json:"projectId,omitempty"`
	Event        domain.AutomationEvent `json:"event"`
}

// automationSettle skips files modified this recently: they may still be
// being copied into the folder.
const automationSettle = 3 * time.Second

// ExpandOutputTemplate fills date and input placeholders in an output path,
// so a scheduled run can write orders-{yyyy-mm}.csv without a wrapper script.
func ExpandOutputTemplate(path, input string, now time.Time) string {
	base := strings.TrimSuffix(filepath.Base(input), filepath.Ext(input))
	return strings.NewReplacer(
		"{yyyy-mm-dd}", now.Format("2006-01-02"),
		"{yyyy-mm}", now.Format("2006-01"),
		"{yyyy}", now.Format("2006"),
		"{mm}", now.Format("01"),
		"{dd}", now.Format("02"),
		"{input}", base,
	).Replace(path)
}

// RunAutomations checks every automation each interval until ctx ends.
func (s *Server) RunAutomations(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			s.CheckAutomations(ctx, now)
		}
	}
}

// CheckAutomations runs every enabled automation that is due at now.
func (s *Server) CheckAutomations(ctx context.Context, now time.Time) {
	s.automationMu.Lock()
	defer s.automationMu.Unlock()
	all, err := s.store.ListAutomations()
	if err != nil {
		log.Printf("automation: list: %v", err)
		return
	}
	for _, a := range all {
		if !a.Enabled || ctx.Err() != nil {
			continue
		}
		due := a.Trigger == domain.TriggerWatch
		if a.Trigger == domain.TriggerSchedule {
			if sched, err := automation.ParseCron(a.Schedule); err == nil {
				next := sched.Next(a.LastCheck.In(time.Local))
				due = !next.IsZero() && !next.After(now)
			}
		}
		if !due {
			continue
		}
		a.LastCheck = now
		s.processAutomation(ctx, a, now, automationSettle, false)
		if err := s.store.SaveAutomation(a); err != nil {
			log.Printf("automation %s: save: %v", a.WorkflowID, err)
		}
	}
}

// processAutomation runs the workflow on each new file in the folder (files
// modified within settle are left for later). With rerunLatest, the newest
// file runs even if it already has.
func (s *Server) processAutomation(ctx context.Context, a *domain.Automation, now time.Time, settle time.Duration, rerunLatest bool) []domain.AutomationEvent {
	var recorded []domain.AutomationEvent
	record := func(wf *domain.Workflow, ev domain.AutomationEvent) {
		a.History = append([]domain.AutomationEvent{ev}, a.History...)
		if len(a.History) > domain.AutomationHistoryLimit {
			a.History = a.History[:domain.AutomationHistoryLimit]
		}
		recorded = append(recorded, ev)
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
	wf, err := s.store.GetWorkflow(a.WorkflowID)
	if err != nil {
		record(nil, domain.AutomationEvent{At: now, Status: "failed", Message: "workflow not found"})
		return recorded
	}
	files, err := automation.Scan(a.Folder, a.Pattern, a.Processed, settle, now)
	if err != nil {
		message := "cannot read folder: " + err.Error()
		if rerunLatest || len(a.History) == 0 || a.History[0].Message != message {
			record(wf, domain.AutomationEvent{At: now, Status: "failed", Message: message})
		}
		return recorded
	}
	if len(files) == 0 && rerunLatest {
		if all, err := automation.List(a.Folder, a.Pattern); err == nil && len(all) > 0 {
			files = all[len(all)-1:]
		}
	}
	if len(files) == 0 {
		if a.Trigger == domain.TriggerSchedule || rerunLatest {
			record(wf, domain.AutomationEvent{At: now, Status: "skipped", Message: "no new files"})
		}
		return recorded
	}
	if a.Processed == nil {
		a.Processed = map[string]string{}
	}
	for _, file := range files {
		if ctx.Err() != nil {
			break
		}
		ev := s.runAutomationFile(ctx, a, wf, file.Path, now)
		// Review and validation failures don't loop. Retry interrupted files on the next launch.
		if ctx.Err() == nil {
			a.Processed[file.Path] = file.Key
		}
		record(wf, ev)
		if fresh, err := s.store.GetWorkflow(a.WorkflowID); err == nil {
			wf = fresh // a first run may have captured contracts
		}
	}
	return recorded
}

// runAutomationFile imports one file and runs the workflow on it, with the
// reference inputs remembered by the app, then writes the output if asked.
func (s *Server) runAutomationFile(ctx context.Context, a *domain.Automation, wf *domain.Workflow, path string, now time.Time) domain.AutomationEvent {
	ev := domain.AutomationEvent{At: now, File: filepath.Base(path)}
	fail := func(status, msg string) domain.AutomationEvent {
		ev.Status, ev.Message = status, msg
		return ev
	}
	ds, err := s.importDataset(ctx, domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: path}, wf.ProjectID)
	if err != nil {
		return fail("failed", "import: "+err.Error())
	}
	inputs := map[string]string{primaryInputKey(wf): ds.ID}
	for _, key := range slices.Sorted(maps.Keys(workflow.ReferencedInputs(wf))) {
		id := wf.SelectedInputs[key]
		if id == "" {
			return fail("failed", fmt.Sprintf("reference input %q has no dataset selected; choose one in the app", key))
		}
		inputs[key] = id
	}
	run := &domain.Run{
		ID: uuid.New().String(), WorkflowID: wf.ID, Status: domain.RunStatusRunning, Phase: domain.RunPhaseParse,
		InputFiles: inputs, StartedAt: time.Now(),
	}
	if err := s.store.SaveRun(run); err != nil {
		return fail("failed", err.Error())
	}
	ev.RunID = run.ID
	// Through the scheduler, like runs started in the app, so the UI sees
	// the same progress events and concurrency limits apply.
	done := make(chan error, 1)
	job, err := s.sched.Submit(scheduler.QueueLocalTransform, func(jobCtx context.Context) error {
		jobCtx, cancel := context.WithCancel(jobCtx)
		defer cancel()
		stop := context.AfterFunc(ctx, cancel)
		defer stop()
		if ctx.Err() != nil {
			cancel()
		}
		err := s.executeRunWithOptions(jobCtx, run, wf, runOptions{failOnDrift: a.FailOnDrift})
		done <- err
		return err
	}, scheduler.WithIDs(run.ID, wf.ID, ""))
	if err != nil {
		_ = s.failRun(run, err.Error())
		return fail("failed", err.Error())
	}
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
wait:
	for {
		select {
		case err = <-done:
			break wait
		case <-tick.C:
			// A job cancelled while queued never calls its work function.
			if state, ok := s.sched.GetJob(job.ID); !ok || state.State == scheduler.JobStateCancelled {
				s.cancelRun(run, "cancelled")
				return fail("failed", "cancelled")
			}
		}
	}
	switch {
	case IsBindingNotReady(err):
		return fail("needs_review", "the file's columns need a mapping decision; open the workflow and run it once")
	case IsCheckFailed(err):
		return fail("check_failed", err.Error())
	case errors.Is(err, ErrInputDrift):
		return fail("drift", "input drift detected; output not written")
	case err != nil:
		return fail("failed", err.Error())
	}
	// The app opens on the newest input next time.
	if fresh, err := s.store.GetWorkflow(wf.ID); err == nil {
		if fresh.SelectedInputs == nil {
			fresh.SelectedInputs = map[string]string{}
		}
		fresh.SelectedInputs[domain.SelectedPrimaryInput] = ds.ID
		_ = s.store.SaveWorkflow(fresh)
	}
	ev.Status = "succeeded"
	ev.Message = fmt.Sprintf("%d rows in → %d rows out", run.Metrics.RowsIn, run.Metrics.RowsOut)
	if len(run.Drift) > 0 {
		ev.Message += fmt.Sprintf(", %d drift warning(s)", len(run.Drift))
	}
	if a.OutputPath != "" && len(run.Artifacts) > 0 {
		outputID, _ := run.Artifacts[0].Meta["datasetId"].(string)
		out := ExpandOutputTemplate(a.OutputPath, path, now)
		if err := validateInboxOutput(a.Folder, out); err != nil {
			return fail("failed", err.Error())
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return fail("failed", "output: "+err.Error())
		}
		if err := s.exportDataset(ctx, outputID, domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: out}); err != nil {
			return fail("failed", "output: "+err.Error())
		}
		ev.Output = out
	}
	return ev
}

// Keep output out of the inbox so it cannot overwrite an input or trigger a loop.
func validateInboxOutput(folder, output string) error {
	dir := filepath.Dir(output)
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	if real, err := filepath.EvalSymlinks(folder); err == nil {
		folder = real
	}
	a, aErr := os.Stat(dir)
	b, bErr := os.Stat(folder)
	if dir == folder || (aErr == nil && bErr == nil && os.SameFile(a, b)) {
		return fmt.Errorf("choose an output directory separate from the inbox")
	}
	return nil
}

// validateAutomation checks settings before they are saved.
func validateAutomation(a *domain.Automation) error {
	if a.Trigger != domain.TriggerWatch && a.Trigger != domain.TriggerSchedule {
		return fmt.Errorf("trigger must be watch or schedule")
	}
	if !filepath.IsAbs(a.Folder) {
		return fmt.Errorf("choose a folder (absolute path)")
	}
	if info, err := os.Stat(a.Folder); err != nil || !info.IsDir() {
		return fmt.Errorf("folder %s does not exist", a.Folder)
	}
	if _, err := automation.MatchPattern(a.Pattern, "probe.csv"); a.Pattern != "" && err != nil {
		return fmt.Errorf("file pattern: %w", err)
	}
	if a.Trigger == domain.TriggerSchedule {
		sched, err := automation.ParseCron(a.Schedule)
		if err != nil {
			return err
		}
		if sched.Next(time.Now()).IsZero() {
			return fmt.Errorf("schedule %q never runs", a.Schedule)
		}
	}
	if a.OutputPath != "" {
		if !filepath.IsAbs(a.OutputPath) {
			return fmt.Errorf("output file must be an absolute path")
		}
		if err := validateInboxOutput(a.Folder, a.OutputPath); err != nil {
			return err
		}
		switch strings.ToLower(filepath.Ext(a.OutputPath)) {
		case ".csv", ".xlsx", ".parquet":
		default:
			return fmt.Errorf("output file must end in .csv, .xlsx or .parquet")
		}
	}
	return nil
}

// AutomationStatus is an automation with its next scheduled check.
type AutomationStatus struct {
	*domain.Automation
	NextRun *time.Time `json:"nextRun,omitempty"`
	// Pending counts files in the folder that have not run yet.
	Pending int `json:"pending"`
}

func automationStatus(a *domain.Automation, now time.Time) AutomationStatus {
	status := AutomationStatus{Automation: a}
	if a.Trigger == domain.TriggerSchedule && a.Enabled {
		if sched, err := automation.ParseCron(a.Schedule); err == nil {
			if next := sched.Next(now); !next.IsZero() {
				status.NextRun = &next
			}
		}
	}
	if files, err := automation.Scan(a.Folder, a.Pattern, a.Processed, 0, now); err == nil {
		status.Pending = len(files)
	}
	return status
}

func (s *Server) handleGetAutomation(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.store.GetWorkflow(id); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	a, err := s.store.GetAutomation(id)
	if err != nil {
		s.internalError(w, err)
		return
	}
	if a == nil {
		writeJSON(w, http.StatusOK, nil)
		return
	}
	writeJSON(w, http.StatusOK, automationStatus(a, time.Now()))
}

// handleSaveAutomation creates or updates a workflow's automation. Files
// already in the folder are treated as processed unless runExisting is set,
// so turning on a watch does not rerun last year's exports.
func (s *Server) handleSaveAutomation(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.store.GetWorkflow(id); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	var req struct {
		Enabled     bool                     `json:"enabled"`
		Trigger     domain.AutomationTrigger `json:"trigger"`
		Folder      string                   `json:"folder"`
		Pattern     string                   `json:"pattern"`
		Schedule    string                   `json:"schedule"`
		OutputPath  string                   `json:"outputPath"`
		FailOnDrift bool                     `json:"failOnDrift"`
		RunExisting bool                     `json:"runExisting"`
	}
	if err := readBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	s.automationMu.Lock()
	defer s.automationMu.Unlock()
	existing, err := s.store.GetAutomation(id)
	if err != nil {
		s.internalError(w, err)
		return
	}
	a := &domain.Automation{WorkflowID: id}
	if existing != nil {
		a = existing
	}
	folder, pattern := filepath.Clean(strings.TrimSpace(req.Folder)), strings.TrimSpace(req.Pattern)
	folderChanged := existing == nil || existing.Folder != folder || existing.Pattern != pattern
	resetClock := existing == nil || !existing.Enabled || existing.Trigger != req.Trigger || existing.Schedule != strings.TrimSpace(req.Schedule)
	a.Enabled, a.Trigger = req.Enabled, req.Trigger
	a.Folder, a.Pattern = folder, pattern
	a.Schedule, a.OutputPath, a.FailOnDrift = strings.TrimSpace(req.Schedule), strings.TrimSpace(req.OutputPath), req.FailOnDrift
	if err := validateAutomation(a); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	now := time.Now()
	if folderChanged {
		a.Processed = map[string]string{}
		if !req.RunExisting {
			files, _ := automation.List(a.Folder, a.Pattern)
			for _, f := range files {
				a.Processed[f.Path] = f.Key
			}
		}
	}
	if resetClock {
		a.LastCheck = now // schedules count from now, not from the past
	}
	if err := s.store.SaveAutomation(a); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, automationStatus(a, now))
}

func (s *Server) handleDeleteAutomation(w http.ResponseWriter, r *http.Request) {
	s.automationMu.Lock()
	defer s.automationMu.Unlock()
	if err := s.store.DeleteAutomation(r.PathValue("id")); err != nil {
		s.internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleRunAutomationNow processes the folder immediately: every new file,
// or the newest file again when nothing is new.
func (s *Server) handleRunAutomationNow(w http.ResponseWriter, r *http.Request) {
	s.automationMu.Lock()
	defer s.automationMu.Unlock()
	a, err := s.store.GetAutomation(r.PathValue("id"))
	if err != nil {
		s.internalError(w, err)
		return
	}
	if a == nil {
		writeError(w, http.StatusNotFound, "this workflow has no watched folder")
		return
	}
	now := time.Now()
	// Run now ignores the settle delay: the user knows the file is complete.
	events := s.processAutomation(r.Context(), a, now, 0, true)
	if err := s.store.SaveAutomation(a); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"automation": automationStatus(a, now), "events": events})
}
