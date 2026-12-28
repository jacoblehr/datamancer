package server

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"datamancer/src/backend/automation"
	"datamancer/src/backend/domain"
)

// AutomationStatus includes the pending count and recent inbox jobs.
type AutomationStatus struct {
	*domain.Automation
	// Pending counts files that have not been attempted yet.
	Pending int                    `json:"pending"`
	Jobs    []domain.AutomationJob `json:"jobs,omitempty"`
}

func (s *Server) automationStatus(a *domain.Automation, now time.Time) AutomationStatus {
	status := AutomationStatus{Automation: a}
	if jobs, err := s.store.ListAutomationJobs(a.WorkflowID, "", domain.AutomationHistoryLimit); err == nil {
		status.Jobs = jobs
	}
	if files, err := automation.List(a.Folder, a.Pattern); err == nil {
		for _, file := range files {
			if a.Baseline[file.Path] == file.Key {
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
		s.writeErr(w, err)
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

// inboxOperation rejects known contention before heavy admission without
// reserving an inbox while waiting for capacity. After admission it tries the
// lock once, since the poller or another request might now own the inbox.
func (s *Server) inboxOperation(heavy func(http.HandlerFunc) http.HandlerFunc, next http.HandlerFunc) http.HandlerFunc {
	busy := func(w http.ResponseWriter) {
		writeError(w, http.StatusConflict, "inbox is busy; retry when its current operation finishes")
	}
	admitted := heavy(func(w http.ResponseWriter, r *http.Request) {
		release := s.automationLocks.tryAcquire(r.PathValue("id"))
		if release == nil {
			busy(w)
			return
		}
		defer release()
		next(w, r)
	})
	return func(w http.ResponseWriter, r *http.Request) {
		if err := r.Context().Err(); err != nil {
			s.writeErr(w, err)
			return
		}
		if s.automationLocks.isBusy(r.PathValue("id")) {
			busy(w)
			return
		}
		admitted(w, r)
	}
}

type automationSettings struct {
	Enabled     bool   `json:"enabled"`
	Folder      string `json:"folder"`
	Pattern     string `json:"pattern"`
	OutputPath  string `json:"outputPath"`
	FailOnDrift bool   `json:"failOnDrift"`
	RunExisting bool   `json:"runExisting"`
}

func (req automationSettings) apply(id string, existing *domain.Automation, now time.Time) (*domain.Automation, error) {
	a := &domain.Automation{
		WorkflowID: id,
		Enabled:    req.Enabled,
		Folder:     filepath.Clean(strings.TrimSpace(req.Folder)), Pattern: strings.TrimSpace(req.Pattern),
		OutputPath: strings.TrimSpace(req.OutputPath), FailOnDrift: req.FailOnDrift,
	}
	if err := validateAutomation(a); err != nil {
		return nil, err
	}
	if existing != nil {
		a.History, a.Baseline, a.LastCheck = existing.History, existing.Baseline, existing.LastCheck
	}
	if existing == nil || existing.Folder != a.Folder || existing.Pattern != a.Pattern {
		// Don't rerun past exports unless explicitly requested for the new inbox.
		a.Baseline = map[string]string{}
		if !req.RunExisting {
			files, err := automation.List(a.Folder, a.Pattern)
			if err != nil {
				return nil, fmt.Errorf("cannot read folder: %w", err)
			}
			for _, file := range files {
				a.Baseline[file.Path] = file.Key
			}
		}
	}
	if existing == nil || !existing.Enabled {
		a.LastCheck = now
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
	if _, err := s.store.GetWorkflow(id); err != nil {
		s.writeErr(w, err)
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
	if err := s.store.DeleteAutomation(id); err != nil {
		s.internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleRunAutomationNow processes settled, unattempted files immediately.
func (s *Server) handleRunAutomationNow(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ctx, finish, err := s.startWorkflowWork(r.Context(), r.Context(), id)
	if err != nil {
		s.writeErr(w, err)
		return
	}
	defer finish()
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
	events := s.processAutomation(ctx, a, now, true)
	if err := s.store.SaveAutomation(a); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"automation": s.automationStatus(a, now), "events": events})
}

func validateAutomation(a *domain.Automation) error {
	if !filepath.IsAbs(a.Folder) {
		return fmt.Errorf("choose a folder (absolute path)")
	}
	if info, err := os.Stat(a.Folder); err != nil || !info.IsDir() {
		return fmt.Errorf("folder %s does not exist", a.Folder)
	}
	if _, err := automation.MatchPattern(a.Pattern, "probe.csv"); err != nil {
		return fmt.Errorf("file pattern: %w", err)
	}
	if a.OutputPath == "" {
		return nil
	}
	if err := validateOutputTemplate(a.OutputPath); err != nil {
		return err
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

func validateOutputTemplate(path string) error {
	if !filepath.IsAbs(path) || !filepath.IsLocal(filepath.Base(path)) {
		return fmt.Errorf("output must be an absolute file path")
	}
	dir := filepath.Dir(path)
	if ExpandOutputTemplate(dir, "input.csv", time.Now()) != dir {
		return fmt.Errorf("output placeholders are only allowed in the filename")
	}
	return nil
}

// Keep output out of the inbox so it cannot overwrite an input or trigger a loop.
// The output directory may not exist yet, so this resolves the deepest part of
// it that does, then compares each directory above with the inbox as files:
// their names can differ (symlinks, Windows short names, letter case).
func validateInboxOutput(folder, output string) error {
	inbox, err := os.Stat(folder)
	if err != nil {
		return fmt.Errorf("folder %s does not exist", folder)
	}
	dir := filepath.Dir(output)
	for {
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			dir = real
			break
		}
		if filepath.Dir(dir) == dir {
			break
		}
		dir = filepath.Dir(dir)
	}
	for {
		if info, err := os.Stat(dir); err == nil && os.SameFile(info, inbox) {
			return fmt.Errorf("choose an output directory separate from the inbox")
		}
		if filepath.Dir(dir) == dir {
			return nil
		}
		dir = filepath.Dir(dir)
	}
}
