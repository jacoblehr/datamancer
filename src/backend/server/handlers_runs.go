package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"datamancer/src/backend/binding"
	"datamancer/src/backend/domain"
	"datamancer/src/backend/duckdb"
	"datamancer/src/backend/events"
	"datamancer/src/backend/scheduler"
	"datamancer/src/backend/store"
	"datamancer/src/backend/transform"
	"datamancer/src/backend/workflow"

	"github.com/google/uuid"
)

// ── Runs ──────────────────────────────────────────────────────────────────────

func (s *Server) handleRun(w http.ResponseWriter, r *http.Request) {
	wfID := r.PathValue("id")
	wf, err := s.store.GetWorkflow(wfID)
	if err != nil {
		s.writeLookupError(w, err)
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
		s.recordFailure(run, "could not schedule the run: "+err.Error())
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, &accepted)
}

func (s *Server) handleGetRun(w http.ResponseWriter, r *http.Request) {
	run, err := s.store.GetRun(r.PathValue("id"))
	if err != nil {
		s.writeLookupError(w, err)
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

// executeRunWithOptions runs the workflow and records the outcome on run:
// succeeded with its output, cancelled when ctx ends first (a cancel or the
// operation time budget), or failed with the error's message.
func (s *Server) executeRunWithOptions(ctx context.Context, run *domain.Run, wf *domain.Workflow, options runOptions) error {
	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()
	// Step snapshots must stay alive until the run records their IDs.
	s.snapshotWork.RLock()
	defer s.snapshotWork.RUnlock()
	err := s.runWorkflow(ctx, run, wf, options)
	switch {
	case err == nil:
		return nil
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		s.cancelRun(run, "cancelled: the run exceeded its time budget")
	case ctx.Err() != nil:
		s.cancelRun(run, "cancelled")
	default:
		if saveErr := s.failRun(run, err.Error()); saveErr != nil {
			return errors.Join(err, fmt.Errorf("record failed run: %w", saveErr))
		}
	}
	return err
}

// runWorkflow validates and binds the run's inputs, applies each planned
// step, and saves the succeeded run. Errors are recorded by the caller.
func (s *Server) runWorkflow(ctx context.Context, run *domain.Run, wf *domain.Workflow, options runOptions) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	started := time.Now()
	if err := captureRunProvenance(run, wf); err != nil {
		return err
	}
	if _, err := workflow.Compile(wf); err != nil {
		return err
	}
	run.Phase = domain.RunPhaseValidate
	current, references, err := s.prepareRunInputs(ctx, run, wf, options.referenceBindings, options.snapshotsOnly || run.ReplayedFrom != "")
	if captureErr := captureRunProvenance(run, wf); captureErr != nil {
		return captureErr
	}
	if err != nil {
		return err
	}
	// Establishing a first contract can refresh the workflow from storage.
	// Compile the whole refreshed plan before publishing any derived dataset.
	plan, err := workflow.Compile(wf)
	if err != nil {
		return err
	}
	rowsIn := current.RowCount
	run.InputDatasetID = current.ID
	if err := s.recordInputDrift(ctx, run, wf, current, references); err != nil {
		return err
	}
	if options.failOnDrift && len(run.Drift) > 0 {
		return ErrInputDrift
	}
	run.Phase = domain.RunPhaseExecute
	_, currentNulls, err := s.duckDB.NullCounts(ctx, current.SnapshotPath, current.Columns)
	if err != nil {
		return err
	}
	for _, planned := range plan {
		if err := ctx.Err(); err != nil {
			return err
		}
		next, err := s.runStep(ctx, run, planned, current, references)
		if err != nil {
			return err
		}
		run.StepDatasetIDs = append(run.StepDatasetIDs, next.ID)
		metrics, nulls, err := s.stepMetrics(ctx, planned, current, next, currentNulls)
		if err != nil {
			return err
		}
		run.StepMetrics = append(run.StepMetrics, metrics)
		if planned.Spec.Op == domain.OpCompare {
			if raw := next.Meta["compareSummary"]; raw != "" {
				var summary domain.CompareSummary
				if err := json.Unmarshal([]byte(raw), &summary); err != nil {
					return err
				}
				summary.StepID, summary.FindingsDataset = planned.Step.ID, next.ID
				failOn, err := compareFailOn(planned.Spec)
				if err != nil {
					return fmt.Errorf("compare step %q: %w", planned.Step.ID, err)
				}
				summary.FailOn = failOn
				if run.CompareSummaries == nil {
					run.CompareSummaries = map[string]domain.CompareSummary{}
				}
				triggers := compareGateTriggers(planned.Step.ID, summary)
				if len(triggers) > 0 {
					summary.GateFailed = true
					run.CompareSummaries[planned.Step.ID] = summary
					run.CheckFailure = &domain.RunCheckFailure{
						StepID: planned.Step.ID, StepName: planned.Step.Name,
						SnapshotID: next.ID, Check: "fail_on", Summary: "compare findings matched fail_on",
						Triggers: triggers,
					}
					return &FindingGateError{RunID: run.ID, Triggers: triggers}
				}
				run.CompareSummaries[planned.Step.ID] = summary
			}
		}
		currentNulls = nulls
		current = next
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := emptiedLimitError(wf, run.StepMetrics); err != nil {
		return err
	}
	finish := time.Now()
	run.Status = domain.RunStatusSucceeded
	run.Phase = domain.RunPhasePublish
	run.FinishedAt = &finish
	run.Metrics = domain.RunMetrics{
		RowsIn:   rowsIn,
		RowsOut:  current.RowCount,
		Duration: finish.Sub(started),
	}
	// Surface the output dataset ID via artifacts.
	run.Artifacts = append(run.Artifacts, domain.Artifact{
		ID:        uuid.New().String(),
		RunID:     run.ID,
		Type:      domain.ArtifactTypeTable,
		Name:      current.Name,
		CreatedAt: finish,
		Meta:      map[string]interface{}{"datasetId": current.ID},
	})
	return s.store.SaveRun(run)
}

// runStep applies one planned step. Its errors name the step; a failed check
// records which rows to sample and reports just the check's summary.
func (s *Server) runStep(ctx context.Context, run *domain.Run, planned workflow.PlannedStep, current *domain.Dataset, references map[string]*domain.Dataset) (*domain.Dataset, error) {
	label := planned.Step.Name
	if label == "" {
		label = planned.Step.ID
	}
	stepSpec := planned.Spec
	if stepSpec.Op == domain.OpCompare {
		// Findings are immutable evidence for this run, not a reusable pipeline
		// cache entry: replay must publish a distinct snapshot reference.
		params := maps.Clone(stepSpec.Params)
		if params == nil {
			params = map[string]any{}
		}
		params["__run_id"] = run.ID
		stepSpec.Params = params
	}
	spec, err := resolveInputs(stepSpec, references)
	if err != nil {
		return nil, fmt.Errorf("step %q: %w", label, err)
	}
	next, err := s.applyDatasetTransform(ctx, current, spec, current.ProjectID, producedByRun)
	if err == nil {
		return next, nil
	}
	var failure *duckdb.CheckError
	if ctx.Err() == nil && (spec.Op == domain.OpAssert || spec.Op == domain.OpJoin) && errors.As(err, &failure) {
		run.CheckFailure = checkFailure(planned.Step, current.ID, spec, failure.Summary)
		err = failure
	}
	return nil, fmt.Errorf("step %q: %w", label, err)
}

var compareGateCategories = []string{"value_discrepancy", "missing", "unexpected", "duplicate_key", "tolerated", "match"}

func compareFailOn(spec domain.TransformSpec) ([]string, error) {
	value, present := spec.Params["fail_on"]
	if !present {
		value, present = spec.Params["failOn"]
	}
	if !present {
		return []string{"value_discrepancy", "missing", "unexpected", "duplicate_key"}, nil
	}
	var raw []string
	switch values := value.(type) {
	case []string:
		raw = append(raw, values...)
	case []any:
		if len(values) > len(compareGateCategories) {
			return nil, fmt.Errorf("fail_on has too many categories")
		}
		for _, item := range values {
			category, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("fail_on categories must be strings")
			}
			raw = append(raw, category)
		}
	case string:
		if strings.TrimSpace(values) != "" {
			raw = strings.Split(values, ",")
		}
	case nil:
	default:
		return nil, fmt.Errorf("fail_on must be a category list")
	}
	allowed := map[string]bool{}
	for _, category := range compareGateCategories {
		allowed[category] = true
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(raw))
	for _, category := range raw {
		category = strings.TrimSpace(category)
		if !allowed[category] {
			return nil, fmt.Errorf("fail_on category %q is not allowed", category)
		}
		if !seen[category] {
			seen[category] = true
			out = append(out, category)
		}
	}
	return out, nil
}

func compareGateTriggers(stepID string, summary domain.CompareSummary) []domain.CompareGateTrigger {
	counts := map[string]int64{
		"value_discrepancy": max(summary.Discrepant-summary.Tolerated, 0),
		"missing":           summary.Missing,
		"unexpected":        summary.Unexpected,
		"duplicate_key":     summary.ExpectedDupes + summary.ActualDupes,
		"tolerated":         summary.Tolerated,
		"match":             summary.Matched,
	}
	selected := map[string]bool{}
	for _, category := range summary.FailOn {
		selected[category] = true
	}
	triggers := make([]domain.CompareGateTrigger, 0, len(summary.FailOn))
	for _, category := range compareGateCategories {
		if selected[category] && counts[category] > 0 {
			triggers = append(triggers, domain.CompareGateTrigger{StepID: stepID, Category: category, Count: counts[category]})
		}
	}
	return triggers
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
	return &duckdb.CheckError{Summary: strings.Join(problems, "; ")}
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
	// Steps that keep every row in place are counted row by row, so values a
	// step fills cannot offset values it empties; others use the net change.
	exact := map[string]int64{}
	if pairs := rowAlignedColumns(planned.Spec, before.Columns); before.RowCount == after.RowCount && len(pairs) > 0 {
		if exact, err = s.duckDB.EmptiedByRow(ctx, before.SnapshotPath, after.SnapshotPath, pairs); err != nil {
			return domain.StepMetrics{}, nil, err
		}
		for column, n := range exact {
			if n > 0 {
				if m.NewNulls == nil {
					m.NewNulls = map[string]int64{}
				}
				m.NewNulls[column] = n
			}
		}
	}
	if before.RowCount == after.RowCount {
		for column, n := range afterNulls {
			if _, counted := exact[column]; counted {
				continue
			}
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

// rowAlignedColumns lists, for steps that keep every row in place (cell
// steps, cast, and a derived column that replaces an existing one), each
// changed column paired with its source column. Other steps return nil.
func rowAlignedColumns(spec domain.TransformSpec, columns []domain.Column) []duckdb.ColumnPair {
	exists := map[string]bool{}
	for _, c := range columns {
		exists[c.Name] = true
	}
	if spec.Op == domain.OpDerived {
		if spec.OutputColumn != "" && exists[spec.OutputColumn] {
			return []duckdb.ColumnPair{{Before: spec.OutputColumn, After: spec.OutputColumn}}
		}
		return nil
	}
	if !transform.CellOp(spec.Op) && spec.Op != domain.OpCast {
		return nil
	}
	if !transform.CanEmpty(spec.Op) {
		return nil // nothing to count; the net check also finds no new empties
	}
	targets := spec.Columns
	if len(targets) == 0 && spec.Column != "" {
		targets = []string{spec.Column}
	}
	var pairs []duckdb.ColumnPair
	for _, name := range targets {
		if !exists[name] {
			return nil
		}
		output := name
		if len(targets) == 1 && spec.OutputColumn != "" && spec.Op != domain.OpCast {
			output = spec.OutputColumn
		}
		pairs = append(pairs, duckdb.ColumnPair{Before: name, After: output})
	}
	return pairs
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
	if err := s.store.SaveRun(run); err != nil {
		log.Printf("run %s: could not record cancellation: %v", run.ID, err)
	}
}

// recordFailure is failRun for paths that are already returning another
// error: a failure to persist the run is logged instead of being lost.
func (s *Server) recordFailure(run *domain.Run, msg string) {
	if err := s.failRun(run, msg); err != nil {
		log.Printf("run %s: could not record failure %q: %v", run.ID, msg, err)
	}
}

// ── Workflow runs list ────────────────────────────────────────────────────────

const maxRunPageSize = 200

func (s *Server) handleListRuns(w http.ResponseWriter, r *http.Request) {
	workflowID := r.PathValue("id")
	query := r.URL.Query()
	var runs []*domain.Run
	var err error
	if !query.Has("limit") && !query.Has("offset") && !query.Has("before") && !query.Has("status") {
		runs, err = s.store.ListRuns(workflowID)
	} else {
		limit, parseErr := strconv.Atoi(query.Get("limit"))
		if parseErr != nil || limit < 1 || limit > maxRunPageSize {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("limit must be an integer from 1 to %d", maxRunPageSize))
			return
		}
		var offset int
		if query.Has("offset") {
			offset, parseErr = strconv.Atoi(query.Get("offset"))
			if parseErr != nil || offset < 0 {
				writeError(w, http.StatusBadRequest, "offset must be a non-negative integer")
				return
			}
		}
		before := query.Get("before")
		if query.Has("before") && (before == "" || query.Has("offset")) {
			writeError(w, http.StatusBadRequest, "before must be a run ID and cannot be combined with offset")
			return
		}
		status := domain.RunStatus(query.Get("status"))
		switch status {
		case "", domain.RunStatusPending, domain.RunStatusRunning, domain.RunStatusSucceeded, domain.RunStatusFailed, domain.RunStatusCancelled:
		default:
			writeError(w, http.StatusBadRequest, "invalid run status")
			return
		}
		runs, err = s.store.ListRunPage(r.Context(), workflowID, store.RunPage{Limit: limit, Offset: offset, Before: before, Status: status})
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusBadRequest, "before must identify a run in this workflow")
			return
		}
	}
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
		s.writeLookupError(w, err)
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
		previous, err = s.store.RunBaseline(ctx, run)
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
