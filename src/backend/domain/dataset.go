package domain

import "time"

// Row is a single data row — a map of column name → value.
type Row = map[string]interface{}

// Dataset is an immutable snapshot of tabular data at a point in the DAG.
// Large datasets are stored on disk; small/preview datasets keep rows in memory.
type Dataset struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Columns   []Column  `json:"columns"`
	Rows      []Row     `json:"rows,omitempty"`
	RowCount  int64     `json:"rowCount"`
	CreatedAt time.Time `json:"createdAt"`
	// SourceID is the ID of the dataset this was derived from (if any).
	SourceID string `json:"sourceId,omitempty"`
	// Source describes where this dataset was imported from. Used to re-load
	// data after an app restart.
	Source DatasetSource `json:"source,omitempty"`
	// SnapshotPath is the private immutable Parquet copy for DuckDB-backed imports.
	// Source remains provenance only once a snapshot has been captured.
	SnapshotPath string `json:"snapshotPath,omitempty"`
	// ProjectID optionally associates this dataset with a project.
	ProjectID string `json:"projectId,omitempty"`
	// Meta carries bounded provenance such as temporal source semantics. It is
	// copied through derived snapshots so post-binding validation sees the same
	// source policy as the importer.
	Meta map[string]string `json:"meta,omitempty"`
}

// Page returns a slice of rows for pagination.
func (d *Dataset) Page(offset, limit int) []Row {
	if offset >= len(d.Rows) {
		return nil
	}
	end := offset + limit
	if end > len(d.Rows) {
		end = len(d.Rows)
	}
	return d.Rows[offset:end]
}

// Column describes a column's structure and basic statistics.
type Column struct {
	Name string     `json:"name"`
	Type ColumnType `json:"type"`
	// DBType is the stored (DuckDB) type, e.g. DECIMAL(10,2) or TIMESTAMP,
	// when known. Type is the coarser semantic type.
	DBType       string   `json:"dbType,omitempty"`
	NullCount    int64    `json:"nullCount"`
	UniqueCount  int64    `json:"uniqueCount"`
	SampleValues []string `json:"sampleValues,omitempty"`
}

// NullRate returns the proportion of null values (0–1).
func (c Column) NullRate(totalRows int64) float64 {
	if totalRows == 0 {
		return 0
	}
	return float64(c.NullCount) / float64(totalRows)
}

// ColumnType is the inferred semantic type of a column's values.
type ColumnType string

const (
	ColumnTypeString  ColumnType = "string"
	ColumnTypeInteger ColumnType = "integer"
	ColumnTypeFloat   ColumnType = "float"
	ColumnTypeBoolean ColumnType = "boolean"
	ColumnTypeDate    ColumnType = "date"
	ColumnTypeJSON    ColumnType = "json"
	ColumnTypeUnknown ColumnType = "unknown"
)
