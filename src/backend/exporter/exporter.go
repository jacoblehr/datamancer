// Package exporter streams snapshot rows to files (StreamRows) and database
// tables (ExportSQL).
package exporter

import (
	"context"
	"database/sql"
	"datamancer/src/backend/sqlident"
	"encoding/json"
	"fmt"
	"math/big"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/duckdb"

	duckdbdriver "github.com/marcboeker/go-duckdb"

	"datamancer/src/backend/dbvalue"

	_ "modernc.org/sqlite"
)

// ExportSQL writes rows streamed from a snapshot query to target.Table in
// one transaction, so a failed export leaves the previous table intact.
// target.Mode chooses how: replace (default) recreates the table, append adds
// rows to it (creating it if missing), upsert inserts rows and updates those
// whose target.Keys already exist. Append and upsert require the existing
// table to have every exported column. The caller checks that upserted rows
// have unique keys (see duckdb.Store.RepeatedKeys).
func ExportSQL(ctx context.Context, columns []domain.Column, rows *sql.Rows, target domain.DatasetSource) error {
	if target.Table == "" {
		return fmt.Errorf("exporter/%s: table is required", target.Type)
	}
	mode, err := ExportMode(target, columns)
	if err != nil {
		return fmt.Errorf("exporter/%s: %w", target.Type, err)
	}
	db, err := openSQLTarget(target)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := writeSQLTable(ctx, db, target.Table, mode, target.Keys, columns, rows); err != nil {
		return fmt.Errorf("exporter/%s: %s table: %w", target.Type, mode, err)
	}
	return nil
}

// ExportMode validates a database target's mode and keys.
func ExportMode(target domain.DatasetSource, columns []domain.Column) (string, error) {
	mode := target.Mode
	if mode == "" {
		mode = domain.ExportModeReplace
	}
	switch mode {
	case domain.ExportModeReplace, domain.ExportModeAppend:
		if len(target.Keys) > 0 {
			return "", fmt.Errorf("keys apply only to mode %q", domain.ExportModeUpsert)
		}
	case domain.ExportModeUpsert:
		if len(target.Keys) == 0 {
			return "", fmt.Errorf("mode %q needs keys: the columns that identify a row", mode)
		}
		for _, key := range target.Keys {
			found := false
			for _, c := range columns {
				found = found || c.Name == key
			}
			if !found {
				return "", fmt.Errorf("key column %q is not in the exported data", key)
			}
		}
	default:
		return "", fmt.Errorf("mode must be %q, %q or %q", domain.ExportModeReplace, domain.ExportModeAppend, domain.ExportModeUpsert)
	}
	if mode != domain.ExportModeReplace && target.Type != domain.DatasetSourceSQLite {
		return "", fmt.Errorf("mode %q is supported for SQLite targets", mode)
	}
	return mode, nil
}

func openSQLTarget(target domain.DatasetSource) (*sql.DB, error) {
	switch target.Type {
	case domain.DatasetSourceParquet:
		return duckdb.OpenDB("")
	case domain.DatasetSourceSQLite:
		dsn, err := SQLiteDSN(target)
		if err != nil {
			return nil, err
		}
		return sql.Open("sqlite", dsn)
	default:
		return nil, fmt.Errorf("exporter: unsupported SQL target %q", target.Type)
	}
}

// SQLiteDSN is the connection string a SQLite export opens: dsn, or else
// filePath. A caller that guards the destination must judge this string, the one
// the driver is given.
//
// filePath is only ever a file name. The driver would read options or a URI out
// of it, so those are refused there. In a dsn, the driver runs each _pragma as
// SQL, several statements included, so one could ATTACH another database.
func SQLiteDSN(target domain.DatasetSource) (string, error) {
	if target.DSN == "" {
		switch {
		case target.FilePath == "":
			return "", fmt.Errorf("exporter/sqlite: filePath or dsn is required")
		case strings.ContainsRune(target.FilePath, '?') || strings.HasPrefix(target.FilePath, "file:"):
			return "", fmt.Errorf("exporter/sqlite: filePath is a file name and cannot contain “?” or start with “file:”; use dsn for options")
		}
		return target.FilePath, nil
	}
	dsn := target.DSN
	if i := strings.IndexByte(dsn, '?'); i >= 0 {
		options, err := url.ParseQuery(dsn[i+1:])
		if err != nil {
			return "", fmt.Errorf("exporter/sqlite: dsn options cannot be read")
		}
		if slices.ContainsFunc(options["_pragma"], func(pragma string) bool { return strings.Contains(pragma, ";") }) {
			return "", fmt.Errorf("exporter/sqlite: a dsn _pragma must be a single statement, without “;”")
		}
	}
	if strings.HasPrefix(dsn, "file:") {
		// SQLite ends the name at %00 and keeps an invalid escape as written.
		if decoded, err := url.PathUnescape(dsn); err != nil || strings.ContainsRune(decoded, 0) {
			return "", fmt.Errorf("exporter/sqlite: dsn has an invalid percent escape")
		}
	}
	return dsn, nil
}

// rowSource is the part of *sql.Rows the exporter reads.
type rowSource interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}

// maxInsertParams bounds the bound parameters per multi-row INSERT, well
// under the limits of every supported driver.
const maxInsertParams = 900

func writeSQLTable(ctx context.Context, db *sql.DB, table, mode string, keys []string, columns []domain.Column, rows rowSource) error {
	if len(columns) == 0 {
		return fmt.Errorf("dataset has no columns")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck

	quotedTable := sqlident.QuoteQualified(table)
	existing, err := tableColumns(ctx, tx, table)
	if err != nil {
		return err
	}
	create := mode == domain.ExportModeReplace || existing == nil
	if mode == domain.ExportModeReplace {
		if _, err := tx.ExecContext(ctx, "DROP TABLE IF EXISTS "+quotedTable); err != nil {
			return err
		}
	} else if existing != nil {
		for _, c := range columns {
			if !existing[strings.ToLower(c.Name)] {
				return fmt.Errorf("existing table %s has no column %q; add it or export with mode replace", table, c.Name)
			}
		}
	}
	if create {
		if err := createTable(ctx, tx, quotedTable, columns); err != nil {
			return err
		}
	}
	conflict := ""
	if mode == domain.ExportModeUpsert {
		if conflict, err = upsertClause(ctx, tx, table, keys, columns); err != nil {
			return err
		}
	}
	if err := load(ctx, tx, quotedTable, conflict, columns, rows); err != nil {
		return err
	}
	return tx.Commit()
}

// tableColumns returns an existing SQLite table's column names (lower case),
// or nil when the table does not exist.
func tableColumns(ctx context.Context, tx *sql.Tx, table string) (map[string]bool, error) {
	schema, name := "main", table
	if before, after, found := strings.Cut(table, "."); found {
		schema, name = before, after
	}
	rows, err := tx.QueryContext(ctx, "SELECT name FROM pragma_table_info(?, ?)", name, schema)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var columns map[string]bool
	for rows.Next() {
		var column string
		if err := rows.Scan(&column); err != nil {
			return nil, err
		}
		if columns == nil {
			columns = map[string]bool{}
		}
		columns[strings.ToLower(column)] = true
	}
	return columns, rows.Err()
}

// upsertClause ensures a unique index on the keys (creating it fails if the
// table already repeats a key) and returns the ON CONFLICT clause.
func upsertClause(ctx context.Context, tx *sql.Tx, table string, keys []string, columns []domain.Column) (string, error) {
	quotedKeys := make([]string, len(keys))
	isKey := map[string]bool{}
	for i, k := range keys {
		quotedKeys[i] = sqlident.Quote(k)
		isKey[k] = true
	}
	schema, name := "", table
	if before, after, found := strings.Cut(table, "."); found {
		schema, name = sqlident.Quote(before)+".", after
	}
	index := schema + sqlident.Quote("datamancer_upsert_"+name)
	if _, err := tx.ExecContext(ctx, "CREATE UNIQUE INDEX IF NOT EXISTS "+index+" ON "+sqlident.Quote(name)+" ("+strings.Join(quotedKeys, ", ")+")"); err != nil {
		return "", fmt.Errorf("existing rows repeat a key on %s, so it cannot be used to upsert: %w", strings.Join(keys, ", "), err)
	}
	var updates []string
	for _, c := range columns {
		if !isKey[c.Name] {
			updates = append(updates, sqlident.Quote(c.Name)+" = excluded."+sqlident.Quote(c.Name))
		}
	}
	if len(updates) == 0 {
		return " ON CONFLICT (" + strings.Join(quotedKeys, ", ") + ") DO NOTHING", nil
	}
	return " ON CONFLICT (" + strings.Join(quotedKeys, ", ") + ") DO UPDATE SET " + strings.Join(updates, ", "), nil
}

// createTable runs DDL, which cannot take bound parameters: names are quoted
// identifiers and types come from columnSQLType's fixed set.
func createTable(ctx context.Context, tx *sql.Tx, quotedTable string, columns []domain.Column) error {
	colDefs := make([]string, len(columns))
	for i, col := range columns {
		colDefs[i] = sqlident.Quote(col.Name) + " " + columnSQLType(col)
	}
	ddl := "CREATE TABLE " + quotedTable + " (" + strings.Join(colDefs, ", ") + ")"
	_, err := tx.ExecContext(ctx, ddl)
	return err
}

// decimalType matches a DuckDB DECIMAL declaration.
var decimalType = regexp.MustCompile(`^DECIMAL\([0-9]{1,2},[0-9]{1,2}\)$`)

// load fills quotedTable with multi-row INSERTs (plus conflict, an upsert's
// ON CONFLICT clause).
func load(ctx context.Context, tx *sql.Tx, quotedTable, conflict string, columns []domain.Column, rows rowSource) error {
	colNames := make([]string, len(columns))
	for i, col := range columns {
		colNames[i] = sqlident.Quote(col.Name)
	}
	batchRows := max(1, min(500, maxInsertParams/len(columns)))
	// An upsert's batches never repeat a key: keys are unique (the caller
	// checks), so a multi-row INSERT cannot update a row it just inserted.
	prefix := fmt.Sprintf("INSERT INTO %s (%s) VALUES ", quotedTable, strings.Join(colNames, ", "))
	statements := map[int]*sql.Stmt{}
	defer func() {
		for _, stmt := range statements {
			stmt.Close() //nolint:errcheck
		}
	}()
	flush := func(args []any) error {
		n := len(args) / len(columns)
		if n == 0 {
			return nil
		}
		stmt := statements[n]
		if stmt == nil {
			var err error
			if stmt, err = tx.PrepareContext(ctx, prefix+valuesClause(n, len(columns))+conflict); err != nil {
				return err
			}
			statements[n] = stmt
		}
		_, err := stmt.ExecContext(ctx, args...)
		return err
	}

	values := make([]any, len(columns))
	pointers := make([]any, len(columns))
	for i := range values {
		pointers[i] = &values[i]
	}
	args := make([]any, 0, batchRows*len(columns))
	for rows.Next() {
		if err := rows.Scan(pointers...); err != nil {
			return err
		}
		for i, v := range values {
			args = append(args, exportValue(v, columns[i]))
		}
		if len(args) == batchRows*len(columns) {
			if err := flush(args); err != nil {
				return err
			}
			args = args[:0]
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return flush(args)
}

// valuesClause returns "(?, ?), (?, ?)" style placeholders for n rows.
func valuesClause(n, width int) string {
	var b strings.Builder
	for r := range n {
		if r > 0 {
			b.WriteString(", ")
		}
		b.WriteByte('(')
		for c := range width {
			if c > 0 {
				b.WriteString(", ")
			}
			b.WriteByte('?')
		}
		b.WriteByte(')')
	}
	return b.String()
}

// exportValue converts DuckDB scan values into types SQL drivers accept.
func exportValue(v any, column domain.Column) any {
	switch t := v.(type) {
	case duckdbdriver.Decimal:
		return dbvalue.DecimalText(t)
	case *big.Int:
		return t.String()
	case []byte:
		// Keep each batched value independent of a source driver's scan buffer.
		return append([]byte(nil), t...)
	case map[string]any, []any:
		encoded, _ := json.Marshal(t)
		return string(encoded)
	case time.Time:
		// SQLite has no date type; store ISO 8601 text, which sorts and
		// compares correctly and is what SQLite's date functions read.
		switch dbType := strings.ToUpper(column.DBType); {
		case dbType == "DATE":
			return t.Format("2006-01-02")
		case strings.HasPrefix(dbType, "TIME") && !strings.HasPrefix(dbType, "TIMESTAMP"):
			return t.Format("15:04:05.999999")
		case strings.Contains(dbType, "TZ") || strings.Contains(dbType, "TIME ZONE"):
			return t.UTC().Format("2006-01-02 15:04:05.999999Z")
		}
		return t.Format("2006-01-02 15:04:05.999999")
	}
	return v
}

// columnSQLType declares a column for a SQLite table from its stored type
// (DBType) when known: DATE, TIME and TIMESTAMP stay distinct and decimals
// keep their precision and scale in the declaration.
func columnSQLType(column domain.Column) string {
	dbType := strings.ToUpper(column.DBType)
	switch {
	case dbType == "DATE":
		return "DATE"
	case decimalType.MatchString(dbType):
		return dbType
	case strings.HasPrefix(dbType, "TIME") && !strings.HasPrefix(dbType, "TIMESTAMP"):
		return "TIME"
	case strings.HasPrefix(dbType, "TIMESTAMP"):
		return "TIMESTAMP"
	}
	switch column.Type {
	case domain.ColumnTypeInteger:
		return "BIGINT"
	case domain.ColumnTypeFloat:
		return "DOUBLE"
	case domain.ColumnTypeBoolean:
		return "BOOLEAN"
	case domain.ColumnTypeDate:
		return "TIMESTAMP"
	case domain.ColumnTypeJSON:
		return "JSON"
	default:
		return "TEXT"
	}
}
