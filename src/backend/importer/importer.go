// Package importer reads raw files into domain.Datasets.
package importer

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"refinery/src/backend/domain"

	_ "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "github.com/marcboeker/go-duckdb"
	_ "modernc.org/sqlite"
)

// Import reads the file at filePath and returns a Dataset.
// The format is inferred from the file extension.
func Import(filePath string) (*domain.Dataset, error) {
	return ImportSource(context.Background(), domain.DatasetSource{
		Type:     domain.DatasetSourceFile,
		FilePath: filePath,
	})
}

// ImportSource imports a dataset from a structured external source.
func ImportSource(ctx context.Context, source domain.DatasetSource) (*domain.Dataset, error) {
	if source.Type == "" {
		source.Type = domain.DatasetSourceFile
	}
	switch source.Type {
	case domain.DatasetSourceFile:
		return importFile(ctx, source.FilePath)
	case domain.DatasetSourceParquet:
		return importParquet(ctx, source)
	case domain.DatasetSourceSQLite, domain.DatasetSourceMySQL, domain.DatasetSourcePostgres:
		return importSQL(ctx, source)
	default:
		return nil, fmt.Errorf("importer: unsupported dataset source %q", source.Type)
	}
}

func importFile(ctx context.Context, filePath string) (*domain.Dataset, error) {
	if err := checkFileBudget(filePath); err != nil {
		return nil, err
	}
	ext := strings.ToLower(filepath.Ext(filePath))
	switch ext {
	case ".csv":
		return importCSV(filePath)
	case ".xlsx", ".xls":
		return importXLSX(filePath)
	case ".json":
		return importJSON(filePath)
	case ".parquet":
		return importParquet(ctx, domain.DatasetSource{Type: domain.DatasetSourceParquet, FilePath: filePath})
	default:
		return nil, fmt.Errorf("importer: unsupported file format %q", ext)
	}
}

// buildDataset constructs a Dataset from a slice of rows, inferring column metadata.
func buildDataset(name string, rows []domain.Row) *domain.Dataset {
	return buildDatasetWithColumns(name, nil, rows)
}

// buildDatasetWithColumns constructs a Dataset and preserves the supplied column order.
func buildDatasetWithColumns(name string, colNames []string, rows []domain.Row) *domain.Dataset {
	if len(colNames) == 0 && len(rows) > 0 {
		seen := make(map[string]bool)
		for _, row := range rows {
			for k := range row {
				if !seen[k] {
					colNames = append(colNames, k)
					seen[k] = true
				}
			}
		}
	}

	if len(rows) == 0 {
		return &domain.Dataset{
			ID:        uuid.New().String(),
			Name:      name,
			Columns:   buildColumns(colNames, rows),
			CreatedAt: time.Now(),
		}
	}

	columns := buildColumns(colNames, rows)
	return &domain.Dataset{
		ID:        uuid.New().String(),
		Name:      name,
		Columns:   columns,
		Rows:      rows,
		RowCount:  int64(len(rows)),
		CreatedAt: time.Now(),
	}
}

func buildColumns(colNames []string, rows []domain.Row) []domain.Column {
	columns := make([]domain.Column, len(colNames))
	for i, name := range colNames {
		col := domain.Column{Name: name}
		uniqueVals := make(map[string]struct{})
		values := make([]interface{}, 0, len(rows))
		for _, row := range rows {
			v := row[name]
			if v == nil || v == "" {
				col.NullCount++
			} else {
				s := fmt.Sprint(v)
				uniqueVals[s] = struct{}{}
				values = append(values, v)
				if len(col.SampleValues) < 5 {
					col.SampleValues = appendIfMissing(col.SampleValues, s)
				}
			}
		}
		col.UniqueCount = int64(len(uniqueVals))
		col.Type = inferColumnType(values)
		columns[i] = col
	}
	return columns
}

func appendIfMissing(slice []string, s string) []string {
	for _, v := range slice {
		if v == s {
			return slice
		}
	}
	return append(slice, s)
}

// rowFromStringMap converts a map[string]string (from CSV) to domain.Row.
func rowFromStringMap(m map[string]string) domain.Row {
	row := make(domain.Row, len(m))
	for k, v := range m {
		if v == "" {
			row[k] = nil
		} else {
			row[k] = v
		}
	}
	return row
}

// jsonValueToString flattens a JSON-decoded value for use in a Row.
func jsonValueToString(v interface{}) interface{} {
	switch val := v.(type) {
	case map[string]interface{}:
		b, _ := json.Marshal(val)
		return string(b)
	case []interface{}:
		b, _ := json.Marshal(val)
		return string(b)
	case float64:
		return val
	case bool:
		return val
	case nil:
		return nil
	default:
		return fmt.Sprint(v)
	}
}

func importParquet(ctx context.Context, source domain.DatasetSource) (*domain.Dataset, error) {
	if source.FilePath == "" {
		return nil, fmt.Errorf("importer/parquet: filePath is required")
	}
	db, err := sql.Open("duckdb", "")
	if err != nil {
		return nil, fmt.Errorf("importer/parquet: open duckdb: %w", err)
	}
	defer db.Close()

	rows, err := db.QueryContext(ctx, `SELECT * FROM read_parquet(?)`, source.FilePath)
	if err != nil {
		return nil, fmt.Errorf("importer/parquet: read %q: %w", source.FilePath, err)
	}
	defer rows.Close()

	name := source.Name
	if name == "" {
		name = filepath.Base(source.FilePath)
	}
	ds, err := datasetFromSQLRows(rows, name)
	if err != nil {
		return nil, fmt.Errorf("importer/parquet: scan rows: %w", err)
	}
	ds.Meta = sourceMeta(source)
	return ds, nil
}

func importSQL(ctx context.Context, source domain.DatasetSource) (*domain.Dataset, error) {
	driver, dsn, err := sqlDriverAndDSN(source)
	if err != nil {
		return nil, err
	}
	query, err := selectQuery(source)
	if err != nil {
		return nil, err
	}

	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, fmt.Errorf("importer/%s: open: %w", source.Type, err)
	}
	defer db.Close()

	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("importer/%s: query: %w", source.Type, err)
	}
	defer rows.Close()

	name := source.Name
	if name == "" {
		name = source.Table
	}
	if name == "" {
		name = string(source.Type) + " query"
	}
	ds, err := datasetFromSQLRows(rows, name)
	if err != nil {
		return nil, fmt.Errorf("importer/%s: scan rows: %w", source.Type, err)
	}
	ds.Meta = sourceMeta(source)
	return ds, nil
}

func datasetFromSQLRows(rows *sql.Rows, name string) (*domain.Dataset, error) {
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}

	if len(cols) > ColumnLimit {
		return nil, fmt.Errorf("%w: more than 1024 columns", ErrResourceLimit)
	}
	result := make([]domain.Row, 0)
	budget := rowBudget{}
	for rows.Next() {
		vals := make([]interface{}, len(cols))
		ptrs := make([]interface{}, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := make(domain.Row, len(cols))
		for i, col := range cols {
			row[col] = normalizeSQLValue(vals[i])
		}
		if err := budget.add(row); err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return buildDatasetWithColumns(name, cols, result), nil
}

func normalizeSQLValue(v interface{}) interface{} {
	switch t := v.(type) {
	case nil:
		return nil
	case []byte:
		return string(t)
	case time.Time:
		return t.Format(time.RFC3339Nano)
	default:
		return t
	}
}

func sqlDriverAndDSN(source domain.DatasetSource) (string, string, error) {
	switch source.Type {
	case domain.DatasetSourceSQLite:
		dsn := source.DSN
		if dsn == "" {
			dsn = source.FilePath
		}
		if dsn == "" {
			return "", "", fmt.Errorf("importer/sqlite: filePath or dsn is required")
		}
		return "sqlite", dsn, nil
	case domain.DatasetSourceMySQL:
		if source.DSN == "" {
			return "", "", fmt.Errorf("importer/mysql: dsn is required")
		}
		return "mysql", source.DSN, nil
	case domain.DatasetSourcePostgres:
		if source.DSN == "" {
			return "", "", fmt.Errorf("importer/postgres: dsn is required")
		}
		return "pgx", source.DSN, nil
	default:
		return "", "", fmt.Errorf("importer: unsupported SQL source %q", source.Type)
	}
}

func validateSelectQuery(q string) error {
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(q)), "select") {
		return errors.New("query must be a SELECT statement")
	}
	return nil
}

func selectQuery(source domain.DatasetSource) (string, error) {
	if source.Query != "" && source.Table != "" {
		return "", fmt.Errorf("importer/%s: specify query or table, not both", source.Type)
	}
	if source.Query != "" {
		if err := validateSelectQuery(source.Query); err != nil {
			return "", fmt.Errorf("importer/%s: %w", source.Type, err)
		}
		return source.Query, nil
	}
	if source.Table == "" {
		return "", fmt.Errorf("importer/%s: table or query is required", source.Type)
	}
	return "SELECT * FROM " + quoteQualifiedIdent(source.Table, identQuote(source.Type)), nil
}

func sourceMeta(source domain.DatasetSource) map[string]string {
	meta := map[string]string{"sourceType": string(source.Type)}
	if source.FilePath != "" {
		meta["filePath"] = source.FilePath
	}
	if source.Table != "" {
		meta["table"] = source.Table
	}
	if source.Query != "" {
		meta["query"] = source.Query
	}
	return meta
}

func inferColumnType(values []interface{}) domain.ColumnType {
	if len(values) == 0 {
		return domain.ColumnTypeUnknown
	}
	typ := domain.ColumnTypeUnknown
	for _, v := range values {
		current := inferValueType(v)
		if current == domain.ColumnTypeUnknown {
			continue
		}
		if typ == domain.ColumnTypeUnknown {
			typ = current
			continue
		}
		if typ == current {
			continue
		}
		if (typ == domain.ColumnTypeInteger && current == domain.ColumnTypeFloat) ||
			(typ == domain.ColumnTypeFloat && current == domain.ColumnTypeInteger) {
			typ = domain.ColumnTypeFloat
			continue
		}
		return domain.ColumnTypeString
	}
	return typ
}

func inferValueType(v interface{}) domain.ColumnType {
	switch t := v.(type) {
	case bool:
		return domain.ColumnTypeBoolean
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return domain.ColumnTypeInteger
	case float32, float64:
		return domain.ColumnTypeFloat
	case time.Time:
		return domain.ColumnTypeDate
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return domain.ColumnTypeUnknown
		}
		if isBoolString(s) {
			return domain.ColumnTypeBoolean
		}
		if _, err := strconv.ParseInt(s, 10, 64); err == nil {
			return domain.ColumnTypeInteger
		}
		if _, err := strconv.ParseFloat(s, 64); err == nil {
			return domain.ColumnTypeFloat
		}
		if isDateString(s) {
			return domain.ColumnTypeDate
		}
		if (strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[")) && json.Valid([]byte(s)) {
			return domain.ColumnTypeJSON
		}
		return domain.ColumnTypeString
	default:
		return domain.ColumnTypeString
	}
}

func isBoolString(s string) bool {
	switch strings.ToLower(s) {
	case "true", "false", "t", "f", "yes", "no":
		return true
	default:
		return false
	}
}

func isDateString(s string) bool {
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02",
		"2006-01-02 15:04:05",
		"01/02/2006",
		"02/01/2006",
	}
	for _, layout := range layouts {
		if _, err := time.Parse(layout, s); err == nil {
			return true
		}
	}
	return false
}

func identQuote(kind domain.DatasetSourceKind) string {
	if kind == domain.DatasetSourceMySQL {
		return "`"
	}
	return `"`
}

func quoteQualifiedIdent(name, quote string) string {
	parts := strings.Split(name, ".")
	quoted := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		quoted = append(quoted, quote+strings.ReplaceAll(part, quote, quote+quote)+quote)
	}
	return strings.Join(quoted, ".")
}

func quoteLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// ListTables opens a connection to the given SQL source and returns the names
// of all user tables visible to that connection.
func ListTables(ctx context.Context, source domain.DatasetSource) ([]string, error) {
	driver, dsn, err := sqlDriverAndDSN(source)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, fmt.Errorf("importer/%s: open: %w", source.Type, err)
	}
	defer db.Close()

	if err := db.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("importer/%s: connect: %w", source.Type, err)
	}

	var q string
	switch source.Type {
	case domain.DatasetSourceSQLite:
		q = `SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`
	case domain.DatasetSourceMySQL:
		q = `SHOW TABLES`
	case domain.DatasetSourcePostgres:
		q = `SELECT tablename FROM pg_tables WHERE schemaname NOT IN ('pg_catalog','information_schema') ORDER BY schemaname, tablename`
	default:
		return nil, fmt.Errorf("importer: unsupported SQL source %q", source.Type)
	}

	rows, err := db.QueryContext(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("importer/%s: list tables: %w", source.Type, err)
	}
	defer rows.Close()

	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		tables = append(tables, name)
	}
	return tables, rows.Err()
}
