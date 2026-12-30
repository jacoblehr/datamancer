package domain

import (
	"maps"
	"slices"
	"time"
)

// Run is a single execution of a Workflow against a bound input.
type Run struct {
	ID           string            `json:"id"`
	WorkflowID   string            `json:"workflowId"`
	Status       RunStatus         `json:"status"`
	Phase        RunPhase          `json:"phase"`
	InputFiles   map[string]string `json:"inputFiles"`        // contractID → file path or captured dataset ID
	Binding      *InputBinding     `json:"binding,omitempty"` // Revalidated against the captured input before execution.
	Provenance   *RunProvenance    `json:"provenance,omitempty"`
	ReplayedFrom string            `json:"replayedFrom,omitempty"`
	Metrics      RunMetrics        `json:"metrics"`
	// OutputDatasetID is the snapshot a successful run published; failed
	// and rejected runs publish nothing.
	OutputDatasetID string `json:"outputDatasetId,omitempty"`
	// InputDatasetID is the canonical (bound) input the steps ran on.
	InputDatasetID string `json:"inputDatasetId,omitempty"`
	// InputStats describes the canonical input, for drift checks.
	InputStats *InputStats `json:"inputStats,omitempty"`
	// ReferenceInputs records the binding and statistics of each named input.
	ReferenceInputs map[string]*RunReferenceInput `json:"referenceInputs,omitempty"`
	// Drift compares the input statistics with the previous successful run's.
	Drift []DriftWarning `json:"drift,omitempty"`
	// DroppedColumns were in the previous run's output and are not in this one
	// because the input no longer has them.
	DroppedColumns []string `json:"droppedColumns,omitempty"`
	// PreviousRunID is the run Drift was compared against.
	PreviousRunID string `json:"previousRunId,omitempty"`
	// StepDatasetIDs are the run's intermediate results (one per step); kept
	// for the latest runs as the step cache, then garbage-collected.
	StepDatasetIDs []string `json:"stepDatasetIds,omitempty"`
	// StepMetrics reports, per executed step, rows in and out and values that
	// became empty (parse failures, invalid values blanked).
	StepMetrics []StepMetrics `json:"stepMetrics,omitempty"`
	// CompareSummaries retains compare-specific counts independently of the
	// findings snapshot and output filtering. The key is the outer step ID.
	CompareSummaries map[string]CompareSummary `json:"compareSummaries,omitempty"`
	CheckFailure     *RunCheckFailure          `json:"checkFailure,omitempty"`
	Error            string                    `json:"error,omitempty"`
	StartedAt        time.Time                 `json:"startedAt"`
	FinishedAt       *time.Time                `json:"finishedAt,omitempty"`
}

// RunProvenance is immutable evidence for a run. Missing provenance means
// capture failed, not that the latest recipe was used.
type RunProvenance struct {
	Recipe       string `json:"recipe"`
	RecipeSHA256 string `json:"recipeSha256"`
	WorkflowName string `json:"workflowName"`
	Engine       string `json:"engine"`
	// Snapshots maps the input contract name to the raw captured dataset ID;
	// resolved bindings stay on Run.Binding and Run.ReferenceInputs.
	Snapshots map[string]string `json:"snapshots,omitempty"`
	// InputStamps records, for inputs given as file paths, each file's
	// modification time and size when the run read it.
	InputStamps map[string]string `json:"inputStamps,omitempty"`
}

// Publication is the last file a user published from a workflow's run.
type Publication struct {
	RunID string    `json:"runId"`
	Path  string    `json:"path"`
	Time  time.Time `json:"time"`
}

// RunCheckFailure describes a rejected check. No failing row values are stored.
type RunCheckFailure struct {
	StepID     string               `json:"stepId"`
	StepName   string               `json:"stepName"`
	SnapshotID string               `json:"snapshotId"`
	Summary    string               `json:"summary"`
	Check      string               `json:"check"`
	Columns    []string             `json:"columns,omitempty"`
	Triggers   []CompareGateTrigger `json:"triggers,omitempty"`
	// Rows counts the snapshot rows that fail the check (0 for row_count).
	Rows int64 `json:"rows,omitempty"`
	// LaterChecks counts the assert steps after the failed one, which did not run.
	LaterChecks int `json:"laterChecks,omitempty"`
}

// CompareGateTrigger identifies one authoritative compare category that caused
// a fail_on policy to reject a run. It intentionally contains no row values.
type CompareGateTrigger struct {
	StepID   string `json:"stepId"`
	Category string `json:"category"`
	Count    int64  `json:"count"`
}

// RunReferenceInput is the resolved reference input used by join or union.
type RunReferenceInput struct {
	Binding   InputBinding `json:"binding"`
	DatasetID string       `json:"datasetId,omitempty"` // canonical (bound) dataset
	Stats     *InputStats  `json:"stats,omitempty"`
	Compared  bool         `json:"compared"` // a baseline existed for this reference
}

// RunStatus is the lifecycle state of a Run.
type RunStatus string

const (
	RunStatusPending   RunStatus = "pending"
	RunStatusRunning   RunStatus = "running"
	RunStatusSucceeded RunStatus = "succeeded"
	RunStatusFailed    RunStatus = "failed"
	RunStatusCancelled RunStatus = "cancelled"
)

// RunPhase is the current execution stage within a running Run.
type RunPhase string

const (
	RunPhaseParse    RunPhase = "parse"
	RunPhaseValidate RunPhase = "validate"
	RunPhaseExecute  RunPhase = "execute"
	RunPhasePublish  RunPhase = "publish"
)

// OutputLabel names what a successful run's RowsOut counts. A final compare
// step publishes its findings, not the rows that passed; later steps make the
// output ordinary rows again.
func (r *Run) OutputLabel() string {
	if n := len(r.StepMetrics); n > 0 && r.StepMetrics[n-1].Op == string(OpCompare) {
		return "findings written"
	}
	return "rows out"
}

// RunMetrics aggregates key stats for a completed Run.
type RunMetrics struct {
	RowsIn   int64         `json:"rowsIn"`
	RowsOut  int64         `json:"rowsOut"`
	Duration time.Duration `json:"duration"`
}

// StepMetrics is what one step did to the data during a run.
type StepMetrics struct {
	StepID  string `json:"stepId"`
	Name    string `json:"name"`
	Op      string `json:"op"`
	RowsIn  int64  `json:"rowsIn"`
	RowsOut int64  `json:"rowsOut"`
	// NewNulls counts, per column, values that were present before the step
	// and empty after it (or empty values in a column the step added).
	NewNulls map[string]int64 `json:"newNulls,omitempty"`
	// ReferenceNewNulls is NewNulls for a compare step's reference_steps,
	// totalled per column. It is kept apart so the contract's emptied-values
	// limits, which describe the run's own data, do not apply to it.
	ReferenceNewNulls map[string]int64 `json:"referenceNewNulls,omitempty"`
}

// EmptiedValues totals NewNulls and ReferenceNewNulls.
func (m StepMetrics) EmptiedValues() int64 {
	var total int64
	for _, n := range m.NewNulls {
		total += n
	}
	for _, n := range m.ReferenceNewNulls {
		total += n
	}
	return total
}

// CompareSummary is the bounded metadata contract for one compare step.
type CompareSummary struct {
	StepID          string                  `json:"stepId"`
	PreviousRunID   string                  `json:"previousRunId,omitempty"`
	FindingsDataset string                  `json:"findingsDataset,omitempty"`
	ExpectedRows    int64                   `json:"expectedRows"`
	ActualRows      int64                   `json:"actualRows"`
	ExpectedUnique  int64                   `json:"expectedUniqueKeys"`
	ActualUnique    int64                   `json:"actualUniqueKeys"`
	ExpectedDupes   int64                   `json:"expectedDuplicateKeys"`
	ActualDupes     int64                   `json:"actualDuplicateKeys"`
	ExpectedNulls   int64                   `json:"expectedNullKeys"`
	ActualNulls     int64                   `json:"actualNullKeys"`
	Matched         int64                   `json:"matched"`
	Discrepant      int64                   `json:"discrepant"`
	Missing         int64                   `json:"missing"`
	Unexpected      int64                   `json:"unexpected"`
	Tolerated       int64                   `json:"tolerated"`
	FieldsCompared  int64                   `json:"fieldsCompared"`
	KeyColumns      []string                `json:"keyColumns,omitempty"`
	ComparedFields  []string                `json:"comparedFields,omitempty"`
	ExcludedColumns []CompareOneSidedColumn `json:"excludedColumns,omitempty"`
	OneSidedColumns []CompareOneSidedColumn `json:"oneSidedColumns,omitempty"`
	FailOn          []string                `json:"failOn,omitempty"`
	GateFailed      bool                    `json:"gateFailed,omitempty"`
	// Tolerances lists the fields allowed to differ. TolerancesRecorded
	// tells an exact comparison apart from a summary that predates the list.
	Tolerances         []CompareTolerance `json:"tolerances,omitempty"`
	TolerancesRecorded bool               `json:"tolerancesRecorded,omitempty"`
	// ReferenceEmptied counts, per column, values reference_steps turned empty.
	ReferenceEmptied map[string]int64 `json:"referenceEmptied,omitempty"`
}

// CompareTolerance is the numeric tolerance of one compared field, named by
// its expected column.
type CompareTolerance struct {
	Field    string  `json:"field"`
	Absolute float64 `json:"absolute,omitempty"`
	Relative float64 `json:"relative,omitempty"`
}

// CompareOneSidedColumn identifies a column present on only one side.
type CompareOneSidedColumn struct {
	Name string `json:"name"`
	Side string `json:"side"` // expected or actual
}

// InputStats summarizes a run's canonical input.
type InputStats struct {
	Rows    int64         `json:"rows"`
	Columns []ColumnStats `json:"columns"`
}

// ColumnStats summarizes one input column.
type ColumnStats struct {
	Name     string     `json:"name"`
	Type     ColumnType `json:"type"`
	Nulls    int64      `json:"nulls"`
	Distinct int64      `json:"distinct"`
	// Values lists every distinct value (as text) for category-like columns:
	// at most EnumValueLimit values, each appearing at least twice on average.
	// New categories are reported as drift.
	Values []string `json:"values,omitempty"`
	// Numeric columns only.
	Mean   *float64 `json:"mean,omitempty"`
	StdDev *float64 `json:"stdDev,omitempty"`
	Min    *float64 `json:"min,omitempty"`
	Max    *float64 `json:"max,omitempty"`
}

// EnumValueLimit is the largest distinct count treated as a category set.
const EnumValueLimit = 50

// ColumnsNotInFile names every column the run's files lacked and it went on
// without stopping: those left out and those filled with empty values. A
// reference input's columns read "input.column".
func (r *Run) ColumnsNotInFile() []string {
	return r.inputColumns(func(b *InputBinding) []string { return append(b.LeftOut(), b.FilledEmpty()...) })
}

// ColumnsLeftOut is the part of ColumnsNotInFile that no enabled step reads
// and the input therefore no longer has.
func (r *Run) ColumnsLeftOut() []string { return r.inputColumns((*InputBinding).LeftOut) }

// ColumnsFilledEmpty is the part of ColumnsNotInFile filled with empty values.
func (r *Run) ColumnsFilledEmpty() []string { return r.inputColumns((*InputBinding).FilledEmpty) }

func (r *Run) inputColumns(names func(*InputBinding) []string) []string {
	columns := names(r.Binding)
	for _, key := range slices.Sorted(maps.Keys(r.ReferenceInputs)) {
		for _, name := range names(&r.ReferenceInputs[key].Binding) {
			columns = append(columns, key+"."+name)
		}
	}
	return columns
}
