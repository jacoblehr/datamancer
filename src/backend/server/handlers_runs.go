package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/http"
	"runtime/debug"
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
		s.writeErr(w, err)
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
	accepted, err := s.queueWorkflowRun(r.Context(), run, wf, runOptions{referenceBindings: req.ReferenceBindings, skipUnused: true})
	if err != nil {
		s.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, accepted)
}

func (s *Server) handleGetRun(w http.ResponseWriter, r *http.Request) {
	run, err := s.store.GetRunContext(r.Context(), r.PathValue("id"))
	if err != nil {
		s.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, run)
}

type runOptions struct {
	failOnDrift       bool
	snapshotsOnly     bool
	referenceBindings map[string]domain.InputBinding
	// skipUnused lets a run started in the app go on without a missing column
	// no step reads. Unattended runs keep requiring every column.
	skipUnused bool
}

// queueWorkflowRun registers before saving the first run record and stays
// registered until the scheduler (including its completion event) is done.
func (s *Server) queueWorkflowRun(admission context.Context, run *domain.Run, wf *domain.Workflow, options runOptions) (*domain.Run, error) {
	ctx, release, err := s.startWorkflowWork(admission, context.Background(), wf.ID)
	if err != nil {
		return nil, err
	}
	if err := s.saveStartedRun(run); err != nil {
		release()
		return nil, err
	}
	accepted := *run
	job := s.submitRun(ctx, run, wf, options)
	go func() {
		defer release()
		// The scheduler publishes and persists the outcome independently.
		_ = job.Wait()
	}()
	return &accepted, nil
}

// submitRun queues the run on the scheduler, which runs one workflow at a
// time; the job's result is executeRunWithOptions's.
func (s *Server) submitRun(ctx context.Context, run *domain.Run, wf *domain.Workflow, options runOptions) *scheduler.Job {
	return s.sched.Submit(ctx, run.ID, func(ctx context.Context) error {
		return s.executeRunWithOptions(ctx, run, wf, options)
	})
}

// executeRunWithOptions runs the workflow and records the outcome on run:
// succeeded with its output, cancelled when ctx ends first (a cancel or the
// operation time budget), or failed with the error's message, including a
// panic's.
func (s *Server) executeRunWithOptions(ctx context.Context, run *domain.Run, wf *domain.Workflow, options runOptions) (err error) {
	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()
	// Step snapshots must stay alive until the run records their IDs.
	s.snapshotWork.RLock()
	defer s.snapshotWork.RUnlock()
	func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("run %s panicked: %v\n%s", run.ID, r, debug.Stack())
				err = fmt.Errorf("internal error: %v", r)
			}
		}()
		err = s.runWorkflow(ctx, run, wf, options)
	}()
	if err == nil {
		return nil
	}
	status, message := domain.RunStatusFailed, err.Error()
	switch ctx.Err() {
	case context.DeadlineExceeded:
		status, message = domain.RunStatusCancelled, "cancelled: the run exceeded its time budget"
	case context.Canceled:
		status, message = domain.RunStatusCancelled, "cancelled"
	}
	if saveErr := s.finishUnsuccessfulRun(run, status, message); saveErr != nil {
		log.Printf("run %s: could not record %s: %v", run.ID, status, saveErr)
		return errors.Join(err, fmt.Errorf("record %s run: %w", status, saveErr))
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
	// Read before the files are, so a change during the run is noticed.
	stamps := inputStamps(run.InputFiles)
	plan, err := workflow.Compile(wf)
	if err != nil {
		return err
	}
	run.Phase = domain.RunPhaseValidate
	current, references, err := s.prepareRunInputs(ctx, run, wf, options.referenceBindings, options.snapshotsOnly || run.ReplayedFrom != "", options.skipUnused)
	if captureErr := captureRunProvenance(run, wf); captureErr != nil {
		return captureErr
	}
	run.Provenance.InputStamps = stamps
	if err != nil {
		return err
	}
	rowsIn := current.RowCount
	// Recorded now so failed runs report it; RowsOut stays 0 until publish.
	run.Metrics.RowsIn = rowsIn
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
	for i, planned := range plan {
		if err := ctx.Err(); err != nil {
			return err
		}
		next, err := s.runStep(ctx, run, planned, current, references)
		if err != nil {
			if run.CheckFailure != nil && run.CheckFailure.StepID == planned.Step.ID {
				for _, later := range plan[i+1:] {
					if later.Spec.Op == domain.OpAssert {
						run.CheckFailure.LaterChecks++
					}
				}
			}
			return err
		}
		run.StepDatasetIDs = append(run.StepDatasetIDs, next.ID)
		metrics, nulls, err := s.stepMetrics(ctx, planned, current, next, currentNulls)
		if err != nil {
			return err
		}
		run.StepMetrics = append(run.StepMetrics, metrics)
		if planned.Spec.Op == domain.OpCompare {
			if err := s.recordCompare(ctx, run, planned, next); err != nil {
				return err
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
	s.recordDroppedColumns(ctx, run, current)
	finish := time.Now()
	run.Status = domain.RunStatusSucceeded
	run.Phase = domain.RunPhasePublish
	run.FinishedAt = &finish
	run.Metrics = domain.RunMetrics{
		RowsIn:   rowsIn,
		RowsOut:  current.RowCount,
		Duration: finish.Sub(started),
	}
	run.OutputDatasetID = current.ID
	return s.store.SaveRun(run)
}

// recordDroppedColumns notes columns the previous run's output had that this
// output lacks because the input no longer has them. A previous output that
// has been cleaned up leaves nothing to compare.
func (s *Server) recordDroppedColumns(ctx context.Context, run *domain.Run, output *domain.Dataset) {
	if run.Binding == nil || run.PreviousRunID == "" {
		return
	}
	previous, err := s.store.GetRunContext(ctx, run.PreviousRunID)
	if err != nil {
		return
	}
	before, err := s.dataset(previous.OutputDatasetID)
	if err != nil {
		return
	}
	has := func(ds *domain.Dataset, name string) bool {
		return slices.ContainsFunc(ds.Columns, func(c domain.Column) bool { return c.Name == name })
	}
	for _, mapping := range run.Binding.ColumnMappings {
		// An earlier run without the column already reported it.
		if mapping.Unused && has(before, mapping.ExpectedName) && !has(output, mapping.ExpectedName) {
			run.DroppedColumns = append(run.DroppedColumns, mapping.ExpectedName)
		}
	}
}

// recordCompare records a compare step's summary on run and fails the run
// when its findings match the step's fail_on gate.
func (s *Server) recordCompare(ctx context.Context, run *domain.Run, planned workflow.PlannedStep, findings *domain.Dataset) error {
	summary, err := compareSummary(planned.Step.ID, findings)
	if err != nil || summary == nil {
		return err
	}
	// The compare step's metrics were appended just before this call.
	run.StepMetrics[len(run.StepMetrics)-1].ReferenceNewNulls = summary.ReferenceEmptied
	if run.CompareSummaries == nil {
		run.CompareSummaries = map[string]domain.CompareSummary{}
	}
	if run.ReplayedFrom == "" {
		previous, err := s.store.PreviousComparison(ctx, run, planned.Step.ID)
		if err != nil {
			return fmt.Errorf("read previous comparison: %w", err)
		}
		summary.PreviousRunID = previous
	}
	triggers := compareGateTriggers(planned.Step.ID, *summary)
	summary.GateFailed = len(triggers) > 0
	run.CompareSummaries[planned.Step.ID] = *summary
	if !summary.GateFailed {
		return nil
	}
	run.CheckFailure = &domain.RunCheckFailure{
		StepID: planned.Step.ID, StepName: planned.Step.Name,
		SnapshotID: findings.ID, Check: "fail_on", Summary: gateSummary(triggers),
		Triggers: triggers,
	}
	return &FindingGateError{RunID: run.ID, Triggers: triggers}
}

// runStep applies one planned step. Its errors name the step; a failed check
// records which rows to sample and reports just the check's summary.
func (s *Server) runStep(ctx context.Context, run *domain.Run, planned workflow.PlannedStep, current *domain.Dataset, references map[string]*domain.Dataset) (*domain.Dataset, error) {
	label := planned.Step.Name
	if label == "" {
		label = planned.Step.ID
	}
	spec, err := resolveInputs(planned.Spec, references)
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
		if spec.Op == domain.OpAssert {
			if rows, err := s.duckDB.CheckFailureCount(ctx, current.SnapshotPath, duckdb.CheckFailureOf(spec)); err == nil {
				run.CheckFailure.Rows = rows
			}
		}
		err = failure
	}
	return nil, fmt.Errorf("step %q: %w", label, err)
}

// gateSummary says in plain words which findings held back a run's output,
// e.g. "3 value differences and 1 missing record held back the output".
func gateSummary(triggers []domain.CompareGateTrigger) string {
	words := map[string][2]string{
		domain.CompareValueDiscrepancy: {"value difference", "value differences"},
		domain.CompareMissing:          {"missing record", "missing records"},
		domain.CompareUnexpected:       {"unexpected record", "unexpected records"},
		domain.CompareDuplicateKey:     {"duplicate key", "duplicate keys"},
		domain.CompareTolerated:        {"difference within tolerance", "differences within tolerance"},
		domain.CompareMatch:            {"matching record", "matching records"},
	}
	parts := make([]string, 0, len(triggers))
	for _, trigger := range triggers {
		forms, ok := words[trigger.Category]
		if !ok {
			forms = [2]string{trigger.Category, trigger.Category}
		}
		word := forms[1]
		if trigger.Count == 1 {
			word = forms[0]
		}
		parts = append(parts, fmt.Sprintf("%d %s", trigger.Count, word))
	}
	switch len(parts) {
	case 0:
		return "The comparison's findings held back the output"
	case 1:
		return parts[0] + " held back the output"
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1] + " held back the output"
}

func compareGateTriggers(stepID string, summary domain.CompareSummary) []domain.CompareGateTrigger {
	counts := map[string]int64{
		domain.CompareValueDiscrepancy: max(summary.Discrepant-summary.Tolerated, 0),
		domain.CompareMissing:          summary.Missing,
		domain.CompareUnexpected:       summary.Unexpected,
		domain.CompareDuplicateKey:     summary.ExpectedDupes + summary.ActualDupes,
		domain.CompareTolerated:        summary.Tolerated,
		domain.CompareMatch:            summary.Matched,
	}
	var triggers []domain.CompareGateTrigger
	for _, category := range summary.FailOn {
		if counts[category] > 0 {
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
		for _, column := range slices.Sorted(maps.Keys(m.ReferenceNewNulls)) {
			lines = append(lines, fmt.Sprintf("step %q: %d value(s) became empty in the reference's %s (reference_steps); two empty values compare as equal", m.Name, m.ReferenceNewNulls[column], column))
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
// values that became empty. A column new in the output is counted only when a
// step derives it row by row from source columns.
func (s *Server) stepMetrics(ctx context.Context, planned workflow.PlannedStep, before, after *domain.Dataset, beforeNulls map[string]int64) (domain.StepMetrics, map[string]int64, error) {
	_, afterNulls, err := s.duckDB.NullCounts(ctx, after.SnapshotPath, after.Columns)
	if err != nil {
		return domain.StepMetrics{}, nil, err
	}
	m := domain.StepMetrics{StepID: planned.Step.ID, Name: planned.Step.Name, Op: string(planned.Spec.Op), RowsIn: before.RowCount, RowsOut: after.RowCount}
	// Compare and aggregate build a new table (findings, groups), so their rows
	// are not the input rows: an equal row count is a coincidence, and their
	// nulls (an absent side, an empty group) were never values a step emptied.
	if planned.Spec.Op == domain.OpCompare || planned.Spec.Op == domain.OpAggregate {
		return m, afterNulls, nil
	}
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
	if planned.Spec.Op == domain.OpDerived && before.RowCount == after.RowCount {
		output := planned.Spec.OutputColumn
		if _, existed := beforeNulls[output]; !existed {
			n, err := s.derivedEmptied(ctx, planned.Spec, before, after)
			if err != nil {
				return domain.StepMetrics{}, nil, err
			}
			if n > 0 {
				m.NewNulls = map[string]int64{output: n}
			}
		}
	}
	if before.RowCount == after.RowCount {
		for column, n := range afterNulls {
			if _, counted := exact[column]; counted {
				continue
			}
			// A column new in the output (a join's lookup value, a renamed
			// column) never held a value here, so its blanks emptied nothing.
			if prior, existed := beforeNulls[column]; existed && n > prior {
				if m.NewNulls == nil {
					m.NewNulls = map[string]int64{}
				}
				m.NewNulls[column] = n - prior
			}
		}
	}
	return m, afterNulls, nil
}

// derivedEmptied counts the values a derived step lost in the new column it
// added: rows left empty although every column the expression reads had content.
func (s *Server) derivedEmptied(ctx context.Context, spec domain.TransformSpec, before, after *domain.Dataset) (int64, error) {
	expression, _ := spec.Params["expression"].(string)
	read, err := duckdb.CheckSQLExpression(expression)
	if err != nil {
		return 0, err
	}
	var sources []string
	for _, name := range read {
		// DuckDB matches column names case-insensitively.
		if i := slices.IndexFunc(before.Columns, func(c domain.Column) bool { return strings.EqualFold(c.Name, name) }); i >= 0 {
			sources = append(sources, before.Columns[i].Name)
		}
	}
	if len(sources) == 0 {
		return 0, nil
	}
	return s.duckDB.EmptiedFromSources(ctx, before.SnapshotPath, after.SnapshotPath, sources, spec.OutputColumn)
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

func (s *Server) finishUnsuccessfulRun(run *domain.Run, status domain.RunStatus, msg string) error {
	now := time.Now()
	run.Status, run.Error, run.FinishedAt = status, msg, &now
	return s.store.SaveRun(run)
}

// recordFailure is for paths that are already returning another error.
func (s *Server) recordFailure(run *domain.Run, msg string) {
	if err := s.finishUnsuccessfulRun(run, domain.RunStatusFailed, msg); err != nil {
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
	run, err := s.store.GetRunContext(r.Context(), id)
	if err != nil {
		s.writeErr(w, err)
		return
	}
	if run.Status != domain.RunStatusRunning {
		writeError(w, http.StatusConflict, "run is not in running state")
		return
	}
	done := s.sched.Cancel(id)
	if done == nil {
		writeError(w, http.StatusConflict, "run is not scheduled")
		return
	}
	// The worker owns the terminal write. Return its durable record rather
	// than overwriting progress or success with the copy read above.
	select {
	case <-done:
	case <-r.Context().Done():
		s.writeErr(w, r.Context().Err())
		return
	}
	run, err = s.store.GetRunContext(r.Context(), id)
	if err != nil {
		s.writeErr(w, err)
		return
	}
	if run.Status != domain.RunStatusCancelled {
		writeError(w, http.StatusConflict, "run did not finish as cancelled")
		return
	}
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
	replacementInputs := domain.ReplacementInputNames(wf)
	for _, key := range slices.Sorted(maps.Keys(references)) {
		// Replacement values belong to the bound snapshot, not statistics or
		// drift logs that may expose literal replacements or key values.
		if replacementInputs[key] {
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
		s.hub.Publish("run.log.appended", events.RunLogPayload{RunID: run.ID, Level: "warn", Message: driftMessage(warning)})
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
