package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"refinery/src/backend/binding"
	"refinery/src/backend/domain"
	"refinery/src/backend/events"
	"refinery/src/backend/scheduler"

	"github.com/google/uuid"
)

// ── Runs ──────────────────────────────────────────────────────────────────────

func (s *Server) handleRun(w http.ResponseWriter, r *http.Request) {
	wfID := r.PathValue("id")
	wf, err := s.store.GetWorkflow(wfID)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	var req struct {
		InputFiles map[string]string    `json:"inputFiles"` // contractID → file path or dataset ID
		Binding    *domain.InputBinding `json:"binding,omitempty"`
	}
	if err := readBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}

	run := &domain.Run{
		ID:         uuid.New().String(),
		WorkflowID: wf.ID,
		Status:     domain.RunStatusRunning,
		Phase:      domain.RunPhaseParse,
		InputFiles: req.InputFiles,
		Binding:    req.Binding,
		StartedAt:  time.Now(),
	}
	if err := s.store.SaveRun(run); err != nil {
		s.internalError(w, err)
		return
	}

	// Snapshot the response before the worker can mutate the run.
	accepted := *run
	// Execute asynchronously via scheduler.
	if _, err := s.sched.Submit(
		scheduler.QueueLocalTransform,
		func(ctx context.Context) error {
			return s.executeRun(ctx, run, wf)
		},
		scheduler.WithIDs(run.ID, wf.ID, ""),
	); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, &accepted)
}

func (s *Server) handleGetRun(w http.ResponseWriter, r *http.Request) {
	run, err := s.store.GetRun(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, run)
}

// executeRun runs the workflow steps sequentially and updates the run record.
func (s *Server) executeRun(ctx context.Context, run *domain.Run, wf *domain.Workflow) error {
	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()
	now := time.Now()

	// Multi-input execution needs an explicit merge model. Never silently choose
	// an arbitrary input from Go map iteration order.
	if len(run.InputFiles) != 1 {
		err := errors.New("workflow runs currently require exactly one input")
		s.failRun(run, err.Error())
		return err
	}

	if _, err := s.compileRun(wf); err != nil {
		s.failRun(run, err.Error())
		return err
	}
	run.Phase = domain.RunPhaseValidate
	current, err := s.prepareRunInput(ctx, run, wf)
	if err != nil {
		if ctx.Err() != nil {
			s.cancelRun(run, "cancelled")
		} else {
			s.failRun(run, err.Error())
		}
		return err
	}
	// Establishing a first contract can refresh the workflow from storage.
	// Compile the whole refreshed plan before publishing any derived dataset.
	plan, err := s.compileRun(wf)
	if err != nil {
		s.failRun(run, err.Error())
		return err
	}
	rowsIn := current.RowCount
	if err := s.persistDataset(current); err != nil {
		s.failRun(run, err.Error())
		return err
	}
	s.tagRunProduced(current, run)
	if err := s.persistDataset(current); err != nil {
		s.failRun(run, err.Error())
		return err
	}
	s.cacheDataset(current)
	run.InputDatasetID = current.ID
	if err := s.recordInputDrift(ctx, run, current); err != nil {
		if ctx.Err() != nil {
			s.cancelRun(run, "cancelled")
		} else {
			s.failRun(run, err.Error())
		}
		return err
	}
	run.Phase = domain.RunPhaseExecute
	for _, planned := range plan {
		if ctx.Err() != nil {
			s.cancelRun(run, "cancelled")
			return ctx.Err()
		}
		newDS, err := s.applyDatasetTransform(ctx, current, planned.Spec)
		if err != nil {
			if ctx.Err() != nil {
				s.cancelRun(run, "cancelled or time budget exceeded")
			} else {
				s.failRun(run, fmt.Sprintf("step %q: %s", planned.Step.Name, err))
			}
			return fmt.Errorf("step %q: %w", planned.Step.Name, err)
		}
		newDS.ProjectID = wf.ProjectID
		s.tagRunProduced(newDS, run)
		if err := s.persistDataset(newDS); err != nil {
			s.failRun(run, err.Error())
			return err
		}
		s.cacheDataset(newDS)
		run.StepDatasetIDs = append(run.StepDatasetIDs, newDS.ID)
		current = newDS
	}
	current.ProjectID = wf.ProjectID
	if err := ctx.Err(); err != nil {
		s.cancelRun(run, "cancelled")
		return err
	}
	if err := s.persistDataset(current); err != nil {
		s.failRun(run, err.Error())
		return err
	}
	s.cacheDataset(current)

	// Record output
	finish := time.Now()
	run.Status = domain.RunStatusSucceeded
	run.Phase = domain.RunPhasePublish
	run.FinishedAt = &finish
	run.Metrics = domain.RunMetrics{
		RowsIn:   rowsIn,
		RowsOut:  current.RowCount,
		Duration: finish.Sub(now),
	}

	// Surface the output dataset ID via artifacts
	run.Artifacts = append(run.Artifacts, domain.Artifact{
		ID:        uuid.New().String(),
		RunID:     run.ID,
		Type:      domain.ArtifactTypeTable,
		Name:      current.Name,
		CreatedAt: finish,
		Meta:      map[string]interface{}{"datasetId": current.ID},
	})

	if err := s.store.SaveRun(run); err != nil {
		s.failRun(run, err.Error())
		return err
	}
	return nil
}

func (s *Server) failRun(run *domain.Run, msg string) {
	now := time.Now()
	run.Status = domain.RunStatusFailed
	run.Error = msg
	run.FinishedAt = &now
	_ = s.store.SaveRun(run)
}

func (s *Server) cancelRun(run *domain.Run, msg string) {
	now := time.Now()
	run.Status = domain.RunStatusCancelled
	run.Error = msg
	run.FinishedAt = &now
	_ = s.store.SaveRun(run)
}

// ── Workflow runs list ────────────────────────────────────────────────────────

func (s *Server) handleListRuns(w http.ResponseWriter, r *http.Request) {
	runs, err := s.store.ListRuns(r.PathValue("id"))
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, runs)
}

// ── Run cancel ────────────────────────────────────────────────────────────────

func (s *Server) handleCancelRun(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	run, err := s.store.GetRun(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if run.Status != domain.RunStatusRunning {
		writeError(w, http.StatusConflict, "run is not in running state")
		return
	}
	if !s.sched.CancelByRun(id) {
		writeError(w, http.StatusConflict, "run is not scheduled")
		return
	}
	s.cancelRun(run, "cancelled")
	writeJSON(w, http.StatusOK, run)
}

// recordInputDrift stores the canonical input's statistics on the run and
// compares them with the workflow's previous successful run.
func (s *Server) recordInputDrift(ctx context.Context, run *domain.Run, input *domain.Dataset) error {
	stats, err := s.duckDB.InputStats(ctx, input.SnapshotPath, input.Columns)
	if err != nil {
		return err
	}
	run.InputStats = stats
	previous, err := s.previousSuccessfulRun(run)
	if err != nil || previous == nil {
		return err
	}
	run.PreviousRunID = previous.ID
	run.Drift = binding.CompareStats(previous.InputStats, stats)
	for _, warning := range run.Drift {
		s.publishRunEvent(run.ID, "run.log.appended", events.RunLogPayload{RunID: run.ID, Level: "warn", Message: driftMessage(warning)})
	}
	return nil
}

func driftMessage(w domain.DriftWarning) string {
	if w.Column == "" {
		return w.Message
	}
	return w.Column + ": " + w.Message
}

// previousSuccessfulRun returns the workflow's latest succeeded run with input
// statistics, started before run.
func (s *Server) previousSuccessfulRun(run *domain.Run) (*domain.Run, error) {
	runs, err := s.store.ListRuns(run.WorkflowID) // newest first
	if err != nil {
		return nil, err
	}
	for _, r := range runs {
		if r.ID != run.ID && r.Status == domain.RunStatusSucceeded && r.InputStats != nil && !r.StartedAt.After(run.StartedAt) {
			return r, nil
		}
	}
	return nil, nil
}

// tagRunProduced marks a dataset created during run as run-produced, which
// makes it eligible for garbage collection once no run references it.
// Datasets reused from the step cache keep their original provenance.
func (s *Server) tagRunProduced(ds *domain.Dataset, run *domain.Run) {
	if ds.Meta[producedByMeta] != "" || ds.CreatedAt.Before(run.StartedAt) {
		return
	}
	if ds.Meta == nil {
		ds.Meta = map[string]string{}
	}
	ds.Meta[producedByMeta] = producedByRun
}
