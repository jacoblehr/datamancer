package domain

// DatasetSourceKind identifies a supported external dataset location.
type DatasetSourceKind string

const (
	DatasetSourceFile     DatasetSourceKind = "file"
	DatasetSourceSQLite   DatasetSourceKind = "sqlite"
	DatasetSourceParquet  DatasetSourceKind = "parquet"
	DatasetSourceMySQL    DatasetSourceKind = "mysql"
	DatasetSourcePostgres DatasetSourceKind = "postgres"
)

// DatasetSource describes where a dataset should be imported from or exported to.
//
// For file/parquet sources, set FilePath.
// For sqlite sources, set FilePath or DSN.
// For mysql/postgres sources, set DSN.
// For database imports, set either Table or Query. For database exports, set Table.
type DatasetSource struct {
	Type     DatasetSourceKind  `json:"type"`
	FilePath string             `json:"filePath,omitempty"`
	DSN      string             `json:"dsn,omitempty"`
	Table    string             `json:"table,omitempty"`
	Query    string             `json:"query,omitempty"`
	Name     string             `json:"name,omitempty"`
	Import   *FileImportOptions `json:"import,omitempty"`
}

// FileImportOptions are retained with file provenance for future imports.
type FileImportOptions struct {
	Sheet     string `json:"sheet,omitempty"`
	Delimiter string `json:"delimiter,omitempty"`
	Encoding  string `json:"encoding,omitempty"`
	// HeaderRow is one-based. Nil means the first row; zero means no header.
	HeaderRow *int `json:"headerRow,omitempty"`
}
