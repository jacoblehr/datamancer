// Package duckdb wraps DuckDB for tabular data storage.
//
// DuckDB holds all imported tables, intermediate transform results,
// preview snapshots, and diff tables. Table names follow stable conventions:
//
//	tbl_artifact_<artifact_id>   – main imported/committed table
//	preview_<run_id>             – lazy preview (first N rows)
//	diff_<run_id>                – diff table against prior version
package duckdb

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"refinery/src/backend/domain"

	duckdbdriver "github.com/marcboeker/go-duckdb"
)

// Store wraps a DuckDB connection pool for tabular operations.
type Store struct {
	db         *sql.DB
	tempDir    string
	budget     Budget   // shared by the engine and each SQL step sandbox
	countCache sync.Map // tableName (string) → int64; invalidated on writes

	gridMu    sync.Mutex // guards gridCache and gridSeq
	gridCache gridMatches
	gridSeq   int
}

// Open opens (or creates) the DuckDB database at path, spilling to a private
// directory under the system temporary directory.
func Open(path string) (*Store, error) { return OpenIn(path, "") }

// SweepTempRoot removes everything in tempRoot. Call it before any store
// uses tempRoot: spill directories left by an abrupt termination are
// otherwise never cleaned up.
func SweepTempRoot(tempRoot string) error {
	entries, err := os.ReadDir(tempRoot)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(tempRoot, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

// OpenIn is Open with spill directories created under tempRoot ("" = the
// system temporary directory).
func OpenIn(path, tempRoot string) (*Store, error) {
	db, err := sql.Open("duckdb", path)
	if err != nil {
		return nil, fmt.Errorf("duckdb: open %q: %w", path, err)
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("duckdb: ping: %w", err)
	}
	// One active query per sidecar prevents concurrent work from multiplying
	// the shared engine budget. DuckDB can spill blocking operators to disk.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if tempRoot != "" {
		if err := os.MkdirAll(tempRoot, 0700); err != nil {
			db.Close()
			return nil, err
		}
	}
	tempDir, err := os.MkdirTemp(tempRoot, "refinery-duckdb-")
	if err != nil {
		db.Close()
		return nil, err
	}
	budget, err := HostBudget(tempRoot)
	if err != nil {
		log.Printf("duckdb: ignoring invalid override: %v", err)
	}
	settings := append(budget.settings(tempDir), "SET preserve_insertion_order = true")
	for _, setting := range settings {
		if _, err := db.Exec(setting); err != nil {
			db.Close()
			os.RemoveAll(tempDir)
			return nil, fmt.Errorf("duckdb: configure bounded execution: %w", err)
		}
	}
	if err := registerUDFs(db); err != nil {
		db.Close()
		os.RemoveAll(tempDir)
		return nil, err
	}
	return &Store{db: db, tempDir: tempDir, budget: budget}, nil
}

// Budget reports the resource limits this store applies.
func (s *Store) Budget() Budget { return s.budget }

// Close shuts down DuckDB and removes its private spill directory.
func (s *Store) Close() error {
	err := s.db.Close()
	if s.tempDir != "" {
		_ = os.RemoveAll(s.tempDir)
	}
	return err
}

// DB exposes the underlying *sql.DB for advanced use.
func (s *Store) DB() *sql.DB { return s.db }

// ── Table naming ──────────────────────────────────────────────────────────────

// ArtifactTableName returns the DuckDB table name for an artifact.
func ArtifactTableName(artifactID string) string {
	return "tbl_artifact_" + sanitizeID(artifactID)
}

// PreviewTableName returns the DuckDB table name for a run preview.
func PreviewTableName(runID string) string {
	return "preview_" + sanitizeID(runID)
}

// DiffTableName returns the DuckDB table name for a run diff.
func DiffTableName(runID string) string {
	return "diff_" + sanitizeID(runID)
}

// sanitizeID replaces hyphens with underscores so IDs are valid SQL identifiers.
func sanitizeID(id string) string {
	return strings.ReplaceAll(id, "-", "_")
}

// ── Import ───────────────────────────────────────────────────────────────────

// ImportCSV registers a CSV file as a DuckDB view so that rows are read
// lazily on demand.  Creating a VIEW (rather than a materialised TABLE) means
// the import completes instantly regardless of file size: DuckDB reads only
// the rows actually requested when PageRows is called later.
func (s *Store) ImportCSV(ctx context.Context, csvPath, tableName string) error {
	q := fmt.Sprintf(`CREATE OR REPLACE VIEW %q AS SELECT * FROM read_csv_auto(%s, header=true)`,
		tableName, quoteLiteral(csvPath))
	_, err := s.db.ExecContext(ctx, q)
	if err != nil {
		return fmt.Errorf("duckdb: import csv: %w", err)
	}
	s.countCache.Delete(tableName)
	return nil
}

// SnapshotParquet writes the current relation to a self-contained Parquet file.
func (s *Store) SnapshotParquet(ctx context.Context, tableName, path string) error {
	projection, err := s.parquetProjection(ctx, tableName)
	if err != nil {
		return fmt.Errorf("duckdb: snapshot parquet: %w", err)
	}
	q := fmt.Sprintf(`COPY (SELECT %s FROM %s) TO %s (FORMAT PARQUET)`, projection, quoteIdent(tableName), quoteLiteral(path))
	if _, err := s.db.ExecContext(ctx, q); err != nil {
		return fmt.Errorf("duckdb: snapshot parquet: %w", err)
	}
	return nil
}

// parquetProjection keeps 128-bit integers lossless. Parquet has no 128-bit
// integer type and DuckDB would store them as DOUBLE, rounding large values.
// Columns whose values fit BIGINT (HUGEINT) or UBIGINT (UHUGEINT) are stored
// as those types; otherwise as exact decimal text.
func (s *Store) parquetProjection(ctx context.Context, tableName string) (string, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT column_name, column_type FROM (DESCRIBE "+quoteIdent(tableName)+")")
	if err != nil {
		return "", err
	}
	type column struct{ name, typ string }
	var columns []column
	for rows.Next() {
		var c column
		if err := rows.Scan(&c.name, &c.typ); err != nil {
			rows.Close()
			return "", err
		}
		columns = append(columns, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return "", err
	}
	selected := make([]string, len(columns))
	for i, c := range columns {
		name := quoteIdent(c.name)
		selected[i] = name
		narrow := map[string]string{"HUGEINT": "BIGINT", "UHUGEINT": "UBIGINT"}[c.typ]
		if narrow == "" {
			continue
		}
		var fits bool
		check := fmt.Sprintf("SELECT coalesce(bool_and(TRY_CAST(%s AS %s) IS NOT NULL) FILTER (WHERE %s IS NOT NULL), true) FROM %s",
			name, narrow, name, quoteIdent(tableName))
		if err := s.db.QueryRowContext(ctx, check).Scan(&fits); err != nil {
			return "", err
		}
		if fits {
			selected[i] = "CAST(" + name + " AS " + narrow + ") AS " + name
		} else {
			selected[i] = "CAST(" + name + " AS VARCHAR) AS " + name
		}
	}
	if len(selected) == 0 {
		return "*", nil
	}
	return strings.Join(selected, ", "), nil
}

// OpenParquetView pages an immutable snapshot without loading it into Go memory.
func (s *Store) OpenParquetView(ctx context.Context, path, viewName string) error {
	q := fmt.Sprintf(`CREATE OR REPLACE VIEW %s AS SELECT * FROM read_parquet(%s)`, quoteIdent(viewName), quoteLiteral(path))
	if _, err := s.db.ExecContext(ctx, q); err != nil {
		return fmt.Errorf("duckdb: open parquet snapshot: %w", err)
	}
	s.countCache.Delete(viewName)
	return nil
}

// DropView removes a DuckDB view if it exists.
func (s *Store) DropView(ctx context.Context, viewName string) error {
	_, err := s.db.ExecContext(ctx, "DROP VIEW IF EXISTS "+quoteIdent(viewName))
	if err == nil {
		s.countCache.Delete(viewName)
	}
	return err
}

// ImportParquet loads a Parquet file into a DuckDB table.
func (s *Store) ImportParquet(ctx context.Context, parquetPath, tableName string) error {
	q := fmt.Sprintf(`CREATE OR REPLACE TABLE %q AS SELECT * FROM read_parquet(%s)`,
		tableName, quoteLiteral(parquetPath))
	_, err := s.db.ExecContext(ctx, q)
	if err == nil {
		s.countCache.Delete(tableName)
	}
	return err
}

// LoadRows loads rows from an existing DuckDB table into a domain.Dataset.
// artificially limits to previewRows rows if > 0.
func (s *Store) LoadRows(ctx context.Context, tableName string, previewRows int) (*domain.Dataset, error) {
	limit := ""
	if previewRows > 0 {
		limit = fmt.Sprintf(" LIMIT %d", previewRows)
	}
	q := fmt.Sprintf(`SELECT * FROM %q%s`, tableName, limit)
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("duckdb: load rows from %q: %w", tableName, err)
	}
	defer rows.Close()
	return scanRows(rows, tableName)
}

// PageRows returns a page of rows from a table.
func (s *Store) PageRows(ctx context.Context, tableName string, offset, limit int) ([]domain.Row, int64, error) {
	// Total count — cached per table to avoid a full scan on every page flip.
	var total int64
	if cached, ok := s.countCache.Load(tableName); ok {
		total = cached.(int64)
	} else {
		countRow := s.db.QueryRowContext(ctx, "SELECT count(*) FROM "+quoteIdent(tableName))
		if err := countRow.Scan(&total); err != nil {
			return nil, 0, fmt.Errorf("duckdb: count %q: %w", tableName, err)
		}
		s.countCache.Store(tableName, total)
	}

	q := fmt.Sprintf(`SELECT * FROM %q LIMIT %d OFFSET %d`, tableName, limit, offset)
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, 0, fmt.Errorf("duckdb: page %q: %w", tableName, err)
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return nil, 0, err
	}

	var result []domain.Row
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, 0, err
		}
		row := make(domain.Row, len(cols))
		for i, c := range cols {
			row[c] = coerceValue(vals[i])
		}
		result = append(result, row)
	}
	return result, total, rows.Err()
}

// ── Transform ────────────────────────────────────────────────────────────────

// ExecSQL executes arbitrary SQL with no result (for CREATE, INSERT, UPDATE, etc.).
func (s *Store) ExecSQL(ctx context.Context, query string) error {
	_, err := s.db.ExecContext(ctx, query)
	if err != nil {
		return fmt.Errorf("duckdb: exec: %w", err)
	}
	return nil
}

// CreateTableAs creates a new table from a SELECT query.
func (s *Store) CreateTableAs(ctx context.Context, newTable, selectSQL string) error {
	q := fmt.Sprintf(`CREATE OR REPLACE TABLE %q AS (%s)`, newTable, selectSQL)
	_, err := s.db.ExecContext(ctx, q)
	if err != nil {
		return fmt.Errorf("duckdb: create table %q: %w", newTable, err)
	}
	s.countCache.Delete(newTable)
	return nil
}

// ColumnTransformSQL generates a DuckDB SELECT that replaces or adds a column.
// operation is a DuckDB SQL expression using the column value as "src".
func ColumnTransformSQL(sourceTable, destTable, column, sqlExpr string, outputMode string, outputColumn string) string {
	col := quoteIdent(column)
	out := col
	if outputMode == "new_column" && outputColumn != "" {
		out = quoteIdent(outputColumn)
	}
	return fmt.Sprintf(
		`CREATE OR REPLACE TABLE %q AS SELECT * REPLACE (%s AS %s) FROM %q`,
		destTable, sqlExpr, out, sourceTable,
	)
}

// ── Schema inspection ─────────────────────────────────────────────────────────

// DescribeTable returns column names and types of a DuckDB table.
func (s *Store) DescribeTable(ctx context.Context, tableName string) ([]domain.Column, error) {
	rows, err := s.db.QueryContext(ctx, "DESCRIBE "+quoteIdent(tableName))
	if err != nil {
		return nil, fmt.Errorf("duckdb: describe %q: %w", tableName, err)
	}
	defer rows.Close()

	var cols []domain.Column
	for rows.Next() {
		var colName, colType string
		var nullable, key, defaultVal, extra any
		if err := rows.Scan(&colName, &colType, &nullable, &key, &defaultVal, &extra); err != nil {
			return nil, err
		}
		cols = append(cols, domain.Column{
			Name: colName,
			Type: mapDuckDBType(colType),
		})
	}
	return cols, rows.Err()
}

// RowCount returns the number of rows in a table.
func (s *Store) RowCount(ctx context.Context, tableName string) (int64, error) {
	var n int64
	row := s.db.QueryRowContext(ctx, "SELECT count(*) FROM "+quoteIdent(tableName))
	if err := row.Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

// TableExists checks whether a table exists.
func (s *Store) TableExists(ctx context.Context, tableName string) (bool, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT count(*) FROM information_schema.tables WHERE table_name = ?`, tableName)
	var n int
	if err := row.Scan(&n); err != nil {
		return false, err
	}
	return n > 0, nil
}

// DropTable removes a table if it exists.
func (s *Store) DropTable(ctx context.Context, tableName string) error {
	_, err := s.db.ExecContext(ctx, "DROP TABLE IF EXISTS "+quoteIdent(tableName))
	if err == nil {
		s.countCache.Delete(tableName)
	}
	return err
}

// ── Profiling ─────────────────────────────────────────────────────────────────

// ProfileColumnSQL returns a DuckDB SQL query for quick column stats.
func ProfileColumnSQL(tableName, column string) string {
	c := quoteIdent(column)
	t := quoteIdent(tableName)
	return fmt.Sprintf(`
		SELECT
			count(*) AS total,
			count(%s) AS non_null,
			count(*) - count(%s) AS null_count,
			count(DISTINCT %s) AS unique_count,
			min(%s::VARCHAR) AS min_val,
			max(%s::VARCHAR) AS max_val
		FROM %s
	`, c, c, c, c, c, t)
}

// ── Helpers ───────────────────────────────────────────────────────────────────

func scanRows(rows *sql.Rows, name string) (*domain.Dataset, error) {
	colNames, err := rows.Columns()
	if err != nil {
		return nil, err
	}

	// Collect all rows
	var allRows []domain.Row
	for rows.Next() {
		vals := make([]any, len(colNames))
		ptrs := make([]any, len(colNames))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := make(domain.Row, len(colNames))
		for i, c := range colNames {
			row[c] = coerceValue(vals[i])
		}
		allRows = append(allRows, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Build column metadata with sample values
	colMap := make(map[string]*domain.Column)
	for _, c := range colNames {
		colMap[c] = &domain.Column{Name: c, Type: domain.ColumnTypeString}
	}
	for _, row := range allRows {
		for c, v := range row {
			if col, ok := colMap[c]; ok {
				if v == nil {
					col.NullCount++
				}
				if len(col.SampleValues) < 5 && v != nil {
					s := fmt.Sprintf("%v", v)
					col.SampleValues = append(col.SampleValues, s)
				}
			}
		}
	}

	cols := make([]domain.Column, 0, len(colNames))
	for _, c := range colNames {
		cols = append(cols, *colMap[c])
	}

	return &domain.Dataset{
		Name:     name,
		Columns:  cols,
		Rows:     allRows,
		RowCount: int64(len(allRows)),
	}, nil
}

// coerceValue normalises DuckDB scan results to JSON-friendly types.
func coerceValue(v any) any {
	if v == nil {
		return nil
	}
	switch t := v.(type) {
	case duckdbdriver.Decimal:
		// Decimal's String method has a pointer receiver, so fmt.Sprint of the
		// value prints the raw struct ("{4 2 1234}"). Use the exact decimal text.
		return t.String()
	case []byte:
		// Try JSON first, fall back to string
		var x any
		if json.Unmarshal(t, &x) == nil {
			return x
		}
		return string(t)
	default:
		return t
	}
}

// mapDuckDBType converts a DuckDB type string to our ColumnType enum.
func mapDuckDBType(duckType string) domain.ColumnType {
	upper := strings.ToUpper(duckType)
	switch {
	case strings.HasPrefix(upper, "INT") || strings.HasPrefix(upper, "UINT") ||
		upper == "BIGINT" || upper == "SMALLINT" || upper == "TINYINT" || upper == "HUGEINT":
		return domain.ColumnTypeInteger
	case strings.HasPrefix(upper, "FLOAT") || strings.HasPrefix(upper, "DOUBLE") ||
		strings.HasPrefix(upper, "DECIMAL") || strings.HasPrefix(upper, "NUMERIC"):
		return domain.ColumnTypeFloat
	case upper == "BOOLEAN":
		return domain.ColumnTypeBoolean
	case strings.HasPrefix(upper, "DATE") || strings.HasPrefix(upper, "TIMESTAMP") ||
		strings.HasPrefix(upper, "TIME"):
		return domain.ColumnTypeDate
	case upper == "JSON":
		return domain.ColumnTypeJSON
	default:
		return domain.ColumnTypeString
	}
}

// quoteLiteral wraps a string value as a DuckDB SQL literal (single-quotes, escaped).
func quoteLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// quoteIdent wraps an identifier in double-quotes.
func quoteIdent(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}
