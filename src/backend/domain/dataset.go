package domain

import "time"

// Row is a single data row — a map of column name → value.
type Row = map[string]any

// Dataset is an immutable table whose rows live in a Parquet snapshot.
type Dataset struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Columns   []Column  `json:"columns"`
	RowCount  int64     `json:"rowCount"`
	CreatedAt time.Time `json:"createdAt"`
	// SourceID is the ID of the dataset this was derived from (if any).
	SourceID string `json:"sourceId,omitempty"`
	// Source describes where this dataset was imported from. Used to re-load
	// data after an app restart.
	Source DatasetSource `json:"source"`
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

// RowSet is a bounded set of rows held in memory, such as a preview page.
type RowSet struct {
	ID       string   `json:"id,omitempty"`
	Name     string   `json:"name"`
	Columns  []Column `json:"columns"`
	Rows     []Row    `json:"rows"`
	RowCount int64    `json:"rowCount"`
}

// Dataset.Meta keys shared across packages.
const (
	// MetaSourceOrdinal ("true") marks a snapshot that carries each row's
	// imported position in a hidden ordinal column.
	MetaSourceOrdinal = "sourceOrdinal"
	// MetaLineageBrokenBy names the operation after which rows no longer map
	// one-to-one onto imported rows.
	MetaLineageBrokenBy = "lineageBrokenBy"
	// MetaTemporal prefixes a column name to record how the importer read its
	// date/time values (for example "naive" for zone-less timestamps).
	MetaTemporal = "temporal:"
	// MetaTemporalVersion distinguishes trustworthy labels from earlier guesses.
	MetaTemporalVersion = "temporalVersion"
	TemporalVersion     = "1"
	TimestampNaive      = "naive"
	TimestampZoned      = "timezone-aware"
)

// TimestampKind is empty when the source semantics cannot be established.
func (d *Dataset) TimestampKind(name string) string {
	if d.Meta[MetaTemporalVersion] != TemporalVersion {
		return ""
	}
	switch kind := d.Meta[MetaTemporal+name]; kind {
	case TimestampNaive, TimestampZoned:
		return kind
	}
	return ""
}

func IsTimestamp(dbType string) bool {
	switch dbType {
	case "TIMESTAMP", "TIMESTAMP_S", "TIMESTAMP_MS", "TIMESTAMP_NS", "TIMESTAMP WITH TIME ZONE", "TIMESTAMPTZ":
		return true
	}
	return false
}

func IsZonedTimestamp(dbType string) bool {
	return dbType == "TIMESTAMP WITH TIME ZONE" || dbType == "TIMESTAMPTZ"
}

// HasSourceOrdinal reports whether the snapshot carries source row ordinals.
func (d *Dataset) HasSourceOrdinal() bool { return d.Meta[MetaSourceOrdinal] == "true" }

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
