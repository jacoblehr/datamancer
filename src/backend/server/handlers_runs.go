package server

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"refinery/src/backend/binding"
	"refinery/src/backend/domain"
	"refinery/src/backend/duckdb"
	"refinery/src/backend/events"
	"refinery/src/backend/scheduler"
	"refinery/src/backend/workflow"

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
		InputFiles        map[string]string              `json:"inputFiles"` // contractID → file path or dataset ID
		Binding           *domain.InputBinding           `json:"binding,omitempty"`
		ReferenceBindings map[string]domain.InputBinding `json:"referenceBindings,omitempty"`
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
			return s.executeRunWithOptions(ctx, run, wf, runOptions{referenceBindings: req.ReferenceBindings})
		},
		scheduler.WithIDs(run.ID, wf.ID, ""),
	); err != nil {
		_ = s.failRun(run, "could not schedule the run: "+err.Error())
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
	return s.executeRunWithOptions(ctx, run, wf, runOptions{})
}

type runOptions struct {
	failOnDrift       bool
	snapshotsOnly     bool
	referenceBindings map[string]domain.InputBinding
}

func (s *Server) executeRunWithOptions(ctx context.Context, run *domain.Run, wf *domain.Workflow, options runOptions) error {
	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()
	// Step snapshots must stay alive until the run records their IDs.
	s.snapshotWork.RLock()
	defer s.snapshotWork.RUnlock()
	if err := ctx.Err(); err != nil {
		s.cancelRun(run, "cancelled or time budget exceeded")
		return err
	}
	now := time.Now()
	if err := captureRunProvenance(run, wf); err != nil {
		_ = s.failRun(run, err.Error())
		return err
	}

	if _, err := s.compileRun(wf); err != nil {
		s.failRun(run, err.Error())
		return err
	}
	run.Phase = domain.RunPhaseValidate
	current, references, err := s.prepareRunInputs(ctx, run, wf, options.referenceBindings, options.snapshotsOnly || run.ReplayedFrom != "")
	if captureErr := captureRunProvenance(run, wf); captureErr != nil {
		_ = s.failRun(run, captureErr.Error())
		return captureErr
	}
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
	if err := s.recordInputDrift(ctx, run, wf, current, references); err != nil {
		if ctx.Err() != nil {
			s.cancelRun(run, "cancelled")
		} else {
			s.failRun(run, err.Error())
		}
		return err
	}
	if options.failOnDrift && len(run.Drift) > 0 {
		if err := s.failRun(run, ErrInputDrift.Error()); err != nil {
			return fmt.Errorf("record drift rejection: %w", err)
		}
		return ErrInputDrift
	}
	run.Phase = domain.RunPhaseExecute
	_, currentNulls, err := s.duckDB.NullCounts(ctx, current.SnapshotPath, current.Columns)
	if err != nil {
		s.failRun(run, err.Error())
		return err
	}
	for _, planned := range plan {
		if ctx.Err() != nil {
			s.cancelRun(run, "cancelled")
			return ctx.Err()
		}
		stepLabel := planned.Step.Name
		if stepLabel == "" {
			stepLabel = planned.Step.ID
		}
		spec, err := resolveInputs(planned.Spec, references)
		if err != nil {
			s.failRun(run, fmt.Sprintf("step %q: %s", stepLabel, err))
			return err
		}
		newDS, err := s.applyDatasetTransform(ctx, current, spec)
		if err != nil {
			if ctx.Err() != nil {
				s.cancelRun(run, "cancelled or time budget exceeded")
			} else {
				if spec.Op == domain.OpAssert && IsCheckFailed(err) {
					run.CheckFailure = checkFailure(planned.Step, current.ID, spec, err)
				}
				s.failRun(run, fmt.Sprintf("step %q: %s", stepLabel, err))
			}
			return fmt.Errorf("step %q: %w", stepLabel, err)
		}
		newDS.ProjectID = wf.ProjectID
		s.tagRunProduced(newDS, run)
		if err := s.persistDataset(newDS); err != nil {
			s.failRun(run, err.Error())
			return err
		}
		s.cacheDataset(newDS)
		run.StepDatasetIDs = append(run.StepDatasetIDs, newDS.ID)
		metrics, nulls, err := s.stepMetrics(ctx, planned, current, newDS, currentNulls)
		if err != nil {
			s.failRun(run, err.Error())
			return err
		}
		run.StepMetrics = append(run.StepMetrics, metrics)
		currentNulls = nulls
		current = newDS
	}
	current.ProjectID = wf.ProjectID
	if err := ctx.Err(); err != nil {
		s.cancelRun(run, "cancelled")
		return err
	}
	if err := emptiedLimitError(wf, run.StepMetrics); err != nil {
		s.failRun(run, err.Error())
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

// StepWarnings describes steps that turned values empty, e.g.
// `step "Parse amount": 6 value(s) became empty in amount`.
func StepWarnings(run *domain.Run) []string {
	var lines []string
	for _, m := range run.StepMetrics {
		for _, column := range slices.Sorted(maps.Keys(m.NewNulls)) {
			lines = append(lines, fmt.Sprintf("step %q: %d value(s) became empty in %s", m.Name, m.NewNulls[column], column))
		}
	}
	return lines
}

// emptiedLimitError fails a run when steps emptied more values in a column
// than its contract allows (columns[].maxEmptied). The error is a check
// failure: headless runs exit 3 and write nothing.
func emptiedLimitError(wf *domain.Workflow, metrics []domain.StepMetrics) error {
	totals := map[string]int64{}
	for _, m := range metrics {
		for column, n := range m.NewNulls {
			totals[column] += n
		}
	}
	var problems []string
	seen := map[string]bool{}
	for _, contract := range wf.InputContracts {
		for _, column := range contract.Schema {
			if column.MaxEmptied == nil || seen[column.Name] {
				continue
			}
			seen[column.Name] = true
			if n := totals[column.Name]; n > *column.MaxEmptied {
				problems = append(problems, fmt.Sprintf("%d value(s) became empty in %s (limit %d)", n, column.Name, *column.MaxEmptied))
			}
		}
	}
	if len(problems) == 0 {
		return nil
	}
	slices.Sort(problems)
	return errors.New(duckdb.CheckFailedPrefix + strings.Join(problems, "; "))
}

// stepMetrics compares a step's output with its input: rows in and out, and
// values that became empty. Columns new in the output count all their nulls.
func (s *Server) stepMetrics(ctx context.Context, planned workflow.PlannedStep, before, after *domain.Dataset, beforeNulls map[string]int64) (domain.StepMetrics, map[string]int64, error) {
	_, afterNulls, err := s.duckDB.NullCounts(ctx, after.SnapshotPath, after.Columns)
	if err != nil {
		return domain.StepMetrics{}, nil, err
	}
	m := domain.StepMetrics{StepID: planned.Step.ID, Name: planned.Step.Name, Op: string(planned.Spec.Op), RowsIn: before.RowCount, RowsOut: after.RowCount}
	// Row-removing steps lower null counts; only value-level steps (same rows)
	// can turn values empty, so compare counts only when rows are unchanged.
	if before.RowCount == after.RowCount {
		for column, n := range afterNulls {
			prior, existed := beforeNulls[column]
			if added := n - prior; added > 0 || (!existed && n > 0) {
				if m.NewNulls == nil {
					m.NewNulls = map[string]int64{}
				}
				if existed {
					m.NewNulls[column] = added
				} else {
					m.NewNulls[column] = n
				}
			}
		}
	}
	return m, afterNulls, nil
}

func (s *Server) failRun(run *domain.Run, msg string) error {
	now := time.Now()
	run.Status = domain.RunStatusFailed
	run.Error = msg
	run.FinishedAt = &now
	return s.store.SaveRun(run)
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

// recordInputDrift compares each canonical input with the matching input
// of the previous successful run, when that run captured its statistics.
func (s *Server) recordInputDrift(ctx context.Context, run *domain.Run, wf *domain.Workflow, input *domain.Dataset, references map[string]*domain.Dataset) error {
	contract := func(id string) *domain.InputContract {
		for i := range wf.InputContracts {
			if wf.InputContracts[i].ID == id {
				return &wf.InputContracts[i]
			}
		}
		return nil
	}
	stats, err := s.duckDB.InputStats(ctx, input.SnapshotPath, input.Columns)
	if err != nil {
		return err
	}
	run.InputStats = stats
	var previous *domain.Run
	if run.ReplayedFrom == "" {
		previous, err = s.previousSuccessfulRun(run)
		if err != nil {
			return err
		}
	}
	if previous != nil {
		run.PreviousRunID = previous.ID
		run.Drift = binding.ApplyDriftPolicies(binding.CompareStats(previous.InputStats, stats), contract(primaryInputKey(wf)))
	}
	correctionInputs := domain.CorrectionInputNames(wf)
	for _, key := range slices.Sorted(maps.Keys(references)) {
		// Correction values belong to the bound snapshot, not statistics or
		// drift logs that may expose literal replacements or key values.
		if correctionInputs[key] {
			continue
		}
		dataset, ref := references[key], run.ReferenceInputs[key]
		ref.Stats, err = s.duckDB.InputStats(ctx, dataset.SnapshotPath, dataset.Columns)
		if err != nil {
			return fmt.Errorf("input %q: %w", key, err)
		}
		if previous != nil {
			if baseline := previous.ReferenceInputs[key]; baseline != nil && baseline.Stats != nil {
				ref.Compared = true
				for _, warning := range binding.ApplyDriftPolicies(binding.CompareStats(baseline.Stats, ref.Stats), contract(key)) {
					warning.InputID = key
					run.Drift = append(run.Drift, warning)
				}
			}
		}
	}
	for _, warning := range run.Drift {
		s.publishRunEvent(run.ID, "run.log.appended", events.RunLogPayload{RunID: run.ID, Level: "warn", Message: driftMessage(warning)})
	}
	return nil
}

func driftMessage(w domain.DriftWarning) string {
	label := w.InputID
	if w.Column != "" {
		if label != "" {
			label += "."
		}
		label += w.Column
	}
	if label != "" {
		return label + ": " + w.Message
	}
	return w.Message
}

// previousSuccessfulRun returns the workflow's latest succeeded run with input
// statistics, started before run.
func (s *Server) previousSuccessfulRun(run *domain.Run) (*domain.Run, error) {
	runs, err := s.store.ListRuns(run.WorkflowID) // newest first
	if err != nil {
		return nil, err
	}
	for _, r := range runs {
		if r.ID != run.ID && r.ReplayedFrom == "" && r.Status == domain.RunStatusSucceeded && r.InputStats != nil && !r.StartedAt.After(run.StartedAt) {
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
