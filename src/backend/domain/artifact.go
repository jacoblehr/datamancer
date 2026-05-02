package domain

import "time"

// Artifact is an output produced by a DAG node (table, chart, diff, log file, etc.).
type Artifact struct {
	ID     string       `json:"id"`
	RunID  string       `json:"runId"`
	StepID string       `json:"stepId"`
	Type   ArtifactType `json:"type"`
	Name   string       `json:"name"`
	// Path is the filesystem path for file-backed artifacts.
	Path      string                 `json:"path,omitempty"`
	CreatedAt time.Time              `json:"createdAt"`
	Meta      map[string]interface{} `json:"meta,omitempty"`
}

// ArtifactType classifies what kind of output an Artifact represents.
type ArtifactType string

const (
	ArtifactTypeTable    ArtifactType = "table"
	ArtifactTypeColumn   ArtifactType = "column"
	ArtifactTypeChart    ArtifactType = "chart"
	ArtifactTypeAnalysis ArtifactType = "analysis"
	ArtifactTypeDiff     ArtifactType = "diff"
	ArtifactTypeFile     ArtifactType = "file"
	ArtifactTypeLogs     ArtifactType = "logs"
)

// DiffSummary describes the changes between two Dataset snapshots.
type DiffSummary struct {
	TotalRows   int64        `json:"totalRows"`
	ChangedRows int64        `json:"changedRows"`
	AddedRows   int64        `json:"addedRows"`
	RemovedRows int64        `json:"removedRows"`
	ColumnDiffs []ColumnDiff `json:"columnDiffs"`
	Warnings    []string     `json:"warnings,omitempty"`
}

// ColumnDiff summarises per-column changes between two snapshots.
type ColumnDiff struct {
	Name          string     `json:"name"`
	TypeBefore    ColumnType `json:"typeBefore"`
	TypeAfter     ColumnType `json:"typeAfter"`
	NullsBefore   int64      `json:"nullsBefore"`
	NullsAfter    int64      `json:"nullsAfter"`
	UniquesBefore int64      `json:"uniquesBefore"`
	UniquesAfter  int64      `json:"uniquesAfter"`
	ParseFailures int64      `json:"parseFailures,omitempty"`
}
