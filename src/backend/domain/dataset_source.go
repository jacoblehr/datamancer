package domain

// DatasetSourceKind identifies a supported external dataset location.
type DatasetSourceKind string

const (
	DatasetSourceFile    DatasetSourceKind = "file"
	DatasetSourceSQLite  DatasetSourceKind = "sqlite"
	DatasetSourceParquet DatasetSourceKind = "parquet"
)

// DatasetSource describes where a dataset should be imported from or exported to.
//
// For file/parquet sources, set FilePath.
// For sqlite sources, set FilePath or DSN.
// For database imports, set either Table or Query. For database exports, set Table.
type DatasetSource struct {
	Type     DatasetSourceKind  `json:"type"`
	FilePath string             `json:"filePath,omitempty"`
	DSN      string             `json:"dsn,omitempty"`
	Table    string             `json:"table,omitempty"`
	Query    string             `json:"query,omitempty"`
	Name     string             `json:"name,omitempty"`
	Import   *FileImportOptions `json:"import,omitempty"`
	// Mode is how a database export writes Table: "replace" (the default)
	// recreates it, "append" adds rows, "upsert" inserts or updates rows by Keys.
	Mode string   `json:"mode,omitempty"`
	Keys []string `json:"keys,omitempty"`
}

// Database export modes (DatasetSource.Mode).
const (
	ExportModeReplace = "replace"
	ExportModeAppend  = "append"
	ExportModeUpsert  = "upsert"
)

// FileImportOptions are retained with file provenance for future imports.
type FileImportOptions struct {
	Sheet     string `json:"sheet,omitempty"`
	Delimiter string `json:"delimiter,omitempty"`
	Encoding  string `json:"encoding,omitempty"`
	// HeaderRow is one-based. Nil means the first row; zero means no header.
	HeaderRow *int `json:"headerRow,omitempty"`
}
