package domain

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
