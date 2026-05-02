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
	Type     DatasetSourceKind `json:"type"`
	FilePath string            `json:"filePath,omitempty"`
	DSN      string            `json:"dsn,omitempty"`
	Table    string            `json:"table,omitempty"`
	Query    string            `json:"query,omitempty"`
	Name     string            `json:"name,omitempty"`
}
