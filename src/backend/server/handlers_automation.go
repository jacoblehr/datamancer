package server

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"refinery/src/backend/automation"
	"refinery/src/backend/domain"
)

// AutomationStatus includes the next scheduled check and recent inbox jobs.
type AutomationStatus struct {
	*domain.Automation
	NextRun *time.Time `json:"nextRun,omitempty"`
	// Pending counts files that have not been attempted yet.
	Pending int                    `json:"pending"`
	Jobs    []domain.AutomationJob `json:"jobs,omitempty"`
}

func (s *Server) automationStatus(a *domain.Automation, now time.Time) AutomationStatus {
	status := AutomationStatus{Automation: a}
	if a.Trigger == domain.TriggerSchedule && a.Enabled {
		if sched, err := automation.ParseCron(a.Schedule); err == nil {
			if next := sched.Next(now); !next.IsZero() {
				status.NextRun = &next
			}
		}
	}
	if jobs, err := s.store.ListAutomationJobs(a.WorkflowID, "", domain.AutomationHistoryLimit); err == nil {
		status.Jobs = jobs
	}
	if files, err := automation.List(a.Folder, a.Pattern); err == nil {
		for _, file := range files {
			if a.Processed[file.Path] == file.Key {
				continue
			}
			job, err := s.store.GetAutomationJob(a.WorkflowID, inboxJobID(a.WorkflowID, file.Path, file.Key))
			if err == nil && (job == nil || job.State == domain.AutomationQueued) {
				status.Pending++
			}
		}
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
	writeJSON(w, http.StatusOK, s.automationStatus(a, time.Now()))
}

func (s *Server) lockAutomationRequest(w http.ResponseWriter, r *http.Request, id string) func() {
	release := s.automationLocks.acquire(r.Context(), id)
	if release == nil {
		writeError(w, http.StatusRequestTimeout, "request cancelled while waiting for the inbox")
	}
	return release
}

type automationSettings struct {
	Enabled     bool                     `json:"enabled"`
	Trigger     domain.AutomationTrigger `json:"trigger"`
	Folder      string                   `json:"folder"`
	Pattern     string                   `json:"pattern"`
	Schedule    string                   `json:"schedule"`
	OutputPath  string                   `json:"outputPath"`
	FailOnDrift bool                     `json:"failOnDrift"`
	RunExisting bool                     `json:"runExisting"`
}

func (req automationSettings) apply(id string, existing *domain.Automation, now time.Time) (*domain.Automation, error) {
	a := &domain.Automation{
		WorkflowID: id,
		Enabled:    req.Enabled, Trigger: req.Trigger,
		Folder: filepath.Clean(strings.TrimSpace(req.Folder)), Pattern: strings.TrimSpace(req.Pattern),
		Schedule: strings.TrimSpace(req.Schedule), OutputPath: strings.TrimSpace(req.OutputPath), FailOnDrift: req.FailOnDrift,
	}
	if err := validateAutomation(a, now); err != nil {
		return nil, err
	}
	if existing != nil {
		a.History, a.Processed, a.LastCheck = existing.History, existing.Processed, existing.LastCheck
	}
	if existing == nil || existing.Folder != a.Folder || existing.Pattern != a.Pattern {
		// Don't rerun past exports unless explicitly requested for the new inbox.
		a.Processed = map[string]string{}
		if !req.RunExisting {
			files, err := automation.List(a.Folder, a.Pattern)
			if err != nil {
				return nil, fmt.Errorf("cannot read folder: %w", err)
			}
			for _, file := range files {
				a.Processed[file.Path] = file.Key
			}
		}
	}
	if existing == nil || !existing.Enabled || existing.Trigger != a.Trigger || existing.Schedule != a.Schedule {
		a.LastCheck = now // schedules count from now, not from the past
	}
	return a, nil
}

func (s *Server) handleSaveAutomation(w http.ResponseWriter, r *http.Request) {
	var req automationSettings
	if err := readBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	id := r.PathValue("id")
	release := s.lockAutomationRequest(w, r, id)
	if release == nil {
		return
	}
	defer release()
	if _, err := s.store.GetWorkflow(id); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	existing, err := s.store.GetAutomation(id)
	if err != nil {
		s.internalError(w, err)
		return
	}
	now := time.Now()
	a, err := req.apply(id, existing, now)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err := s.store.SaveAutomation(a); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.automationStatus(a, now))
}

func (s *Server) handleDeleteAutomation(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	release := s.lockAutomationRequest(w, r, id)
	if release == nil {
		return
	}
	defer release()
	if err := s.store.DeleteAutomation(id); err != nil {
		s.internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleRunAutomationNow processes settled, unattempted files immediately.
func (s *Server) handleRunAutomationNow(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	release := s.lockAutomationRequest(w, r, id)
	if release == nil {
		return
	}
	defer release()
	a, err := s.store.GetAutomation(id)
	if err != nil {
		s.internalError(w, err)
		return
	}
	if a == nil {
		writeError(w, http.StatusNotFound, "this workflow has no watched folder")
		return
	}
	now := time.Now()
	if err := s.recoverInboxJobs(id, now); err != nil {
		s.internalError(w, err)
		return
	}
	events := s.processAutomation(r.Context(), a, now, true)
	if err := s.store.SaveAutomation(a); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"automation": s.automationStatus(a, now), "events": events})
}

func validateAutomation(a *domain.Automation, now time.Time) error {
	if a.Trigger != domain.TriggerWatch && a.Trigger != domain.TriggerSchedule {
		return fmt.Errorf("trigger must be watch or schedule")
	}
	if !filepath.IsAbs(a.Folder) {
		return fmt.Errorf("choose a folder (absolute path)")
	}
	if info, err := os.Stat(a.Folder); err != nil || !info.IsDir() {
		return fmt.Errorf("folder %s does not exist", a.Folder)
	}
	if _, err := automation.MatchPattern(a.Pattern, "probe.csv"); err != nil {
		return fmt.Errorf("file pattern: %w", err)
	}
	if a.Trigger == domain.TriggerSchedule {
		sched, err := automation.ParseCron(a.Schedule)
		if err != nil {
			return err
		}
		if sched.Next(now).IsZero() {
			return fmt.Errorf("schedule %q never runs", a.Schedule)
		}
	}
	if a.OutputPath == "" {
		return nil
	}
	if !filepath.IsAbs(a.OutputPath) {
		return fmt.Errorf("output file must be an absolute path")
	}
	if err := validateInboxOutput(a.Folder, a.OutputPath); err != nil {
		return err
	}
	switch strings.ToLower(filepath.Ext(a.OutputPath)) {
	case ".csv", ".xlsx", ".parquet":
		return nil
	default:
		return fmt.Errorf("output file must end in .csv, .xlsx or .parquet")
	}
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
