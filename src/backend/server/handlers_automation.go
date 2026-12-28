package server

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"datamancer/src/backend/automation"
	"datamancer/src/backend/domain"
)

// AutomationStatus includes the pending count and recent inbox jobs. When
// status cannot be read, StatusError says why and Pending is omitted, so the
// failure never looks like an idle inbox. The saved settings are still returned
// so they can be repaired, paused or removed.
type AutomationStatus struct {
	*domain.Automation
	Pending     *int                   `json:"pending,omitempty"`
	Jobs        []domain.AutomationJob `json:"jobs,omitempty"`
	StatusError string                 `json:"statusError,omitempty"`
}

func (s *Server) automationStatus(a *domain.Automation) AutomationStatus {
	status := AutomationStatus{Automation: a}
	jobs, jobsErr := s.store.ListAutomationJobs(a.WorkflowID, "", domain.AutomationHistoryLimit)
	status.Jobs = jobs
	files, err := automation.List(a.Folder, a.Pattern)
	if err != nil {
		log.Printf("automation %s: list inbox for status: %v", a.WorkflowID, err)
		status.StatusError = "Cannot read the inbox folder. Check that it exists and is accessible."
		return status
	}
	if jobsErr != nil {
		return inboxJobStatusError(status, jobsErr)
	}
	pending := 0
	for _, file := range files {
		if a.Baseline[file.Path] == file.Key {
			continue
		}
		job, err := s.store.GetAutomationJob(a.WorkflowID, inboxJobID(a.WorkflowID, file.Path, file.Key))
		if err != nil {
			return inboxJobStatusError(status, err)
		}
		if job == nil || job.State == domain.AutomationQueued {
			pending++
		}
	}
	status.Pending = &pending
	return status
}

func inboxJobStatusError(status AutomationStatus, err error) AutomationStatus {
	log.Printf("automation %s: read inbox jobs for status: %v", status.WorkflowID, err)
	status.StatusError = "Could not read inbox job status. Trying again automatically."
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
	writeJSON(w, http.StatusOK, s.automationStatus(a))
}

func (s *Server) inboxOperation(heavy func(http.HandlerFunc) http.HandlerFunc, next http.HandlerFunc) http.HandlerFunc {
	return s.withInboxLock(heavy, func(w http.ResponseWriter, r *http.Request, release func()) {
		defer release()
		next(w, r)
	})
}

// backgroundInboxOperation validates the request under the HTTP budget, then
// transfers ownership of the inbox lock and lifecycle registration to the worker.
func (s *Server) backgroundInboxOperation(heavy func(http.HandlerFunc) http.HandlerFunc, prepare func(http.ResponseWriter, *http.Request) func(context.Context)) http.HandlerFunc {
	return s.withInboxLock(heavy, func(w http.ResponseWriter, r *http.Request, release func()) {
		ctx, finish, err := s.startWorkflowWork(r.Context(), context.Background(), r.PathValue("id"))
		if err != nil {
			release()
			s.writeErr(w, err)
			return
		}
		transferred := false
		defer func() {
			if !transferred {
				release()
				finish()
			}
		}()
		work := prepare(w, r)
		if work == nil {
			return
		}
		transferred = true
		go func() {
			defer finish()
			defer release()
			work(ctx)
		}()
		writeJSON(w, http.StatusAccepted, map[string]bool{"accepted": true})
	})
}

// withInboxLock rejects known contention before heavy admission without
// reserving an inbox while waiting for capacity. Its callback owns release.
func (s *Server) withInboxLock(heavy func(http.HandlerFunc) http.HandlerFunc, next func(http.ResponseWriter, *http.Request, func())) http.HandlerFunc {
	busy := func(w http.ResponseWriter) {
		writeError(w, http.StatusConflict, "inbox is busy; retry when its current operation finishes")
	}
	admitted := heavy(func(w http.ResponseWriter, r *http.Request) {
		release := s.automationLocks.tryAcquire(r.PathValue("id"))
		if release == nil {
			busy(w)
			return
		}
		next(w, r, release)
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
		s.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.automationStatus(a))
}

func (s *Server) handleDeleteAutomation(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.DeleteAutomation(id); err != nil {
		s.internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// prepareRunAutomationNow accepts a check without waiting for the batch.
func (s *Server) prepareRunAutomationNow(w http.ResponseWriter, r *http.Request) func(context.Context) {
	id := r.PathValue("id")
	a, err := s.store.GetAutomation(id)
	if err != nil {
		s.internalError(w, err)
		return nil
	}
	if a == nil {
		writeError(w, http.StatusNotFound, "this workflow has no watched folder")
		return nil
	}
	return func(ctx context.Context) {
		if ctx.Err() != nil {
			return
		}
		now := time.Now()
		if err := s.recoverInboxJobs(id, now); err != nil {
			s.recordAutomation(a, nil, domain.AutomationEvent{At: now, Status: domain.AutomationFailed, Message: "cannot recover inbox jobs: " + err.Error()})
			return
		}
		s.processAutomation(ctx, a, now, true)
	}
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
