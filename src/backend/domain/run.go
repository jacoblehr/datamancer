package domain

import "time"

// Run is a single execution of a Workflow against a bound input.
type Run struct {
	ID         string            `json:"id"`
	WorkflowID string            `json:"workflowId"`
	Status     RunStatus         `json:"status"`
	Phase      RunPhase          `json:"phase"`
	InputFiles map[string]string `json:"inputFiles"`        // contractID → file path or captured dataset ID
	Binding    *InputBinding     `json:"binding,omitempty"` // Revalidated against the captured input before execution.
	Artifacts  []Artifact        `json:"artifacts,omitempty"`
	Metrics    RunMetrics        `json:"metrics"`
	Error      string            `json:"error,omitempty"`
	StartedAt  time.Time         `json:"startedAt"`
	FinishedAt *time.Time        `json:"finishedAt,omitempty"`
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
	RunPhasePlan     RunPhase = "plan"
	RunPhasePreview  RunPhase = "preview"
	RunPhaseExecute  RunPhase = "execute"
	RunPhaseCommit   RunPhase = "commit"
	RunPhaseAnalyze  RunPhase = "analyze"
	RunPhasePublish  RunPhase = "publish"
)

// RunMetrics aggregates key stats for a completed Run.
type RunMetrics struct {
	RowsIn      int64         `json:"rowsIn"`
	RowsOut     int64         `json:"rowsOut"`
	RowsChanged int64         `json:"rowsChanged"`
	Duration    time.Duration `json:"duration"`
	CacheHits   int           `json:"cacheHits"`
}

// StepResult holds the output of a single step within a Run.
type StepResult struct {
	StepID    string        `json:"stepId"`
	DatasetID string        `json:"datasetId"`
	Status    RunStatus     `json:"status"`
	Error     string        `json:"error,omitempty"`
	Duration  time.Duration `json:"duration"`
}
