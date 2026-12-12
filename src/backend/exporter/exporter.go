// Package exporter streams snapshot rows to files (StreamRows) and database
// tables (ExportSQL).
package exporter

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"refinery/src/backend/domain"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	duckdbdriver "github.com/marcboeker/go-duckdb"
	_ "modernc.org/sqlite"
)

// ExportSQL replaces target.Table with rows streamed from a snapshot query.
// A failed export leaves the previous table intact: SQLite, Postgres and
// DuckDB replace it in one transaction; MySQL, whose DDL commits implicitly,
// loads a staging table and swaps it in with one atomic RENAME TABLE.
func ExportSQL(ctx context.Context, columns []domain.Column, rows *sql.Rows, target domain.DatasetSource) error {
	if target.Table == "" {
		return fmt.Errorf("exporter/%s: table is required", target.Type)
	}
	db, err := openSQLTarget(target)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := replaceSQLTable(ctx, db, target.Type, target.Table, columns, rows); err != nil {
		return fmt.Errorf("exporter/%s: replace table: %w", target.Type, err)
	}
	return nil
}

func openSQLTarget(target domain.DatasetSource) (*sql.DB, error) {
	switch target.Type {
	case domain.DatasetSourceParquet:
		return sql.Open("duckdb", "")
	case domain.DatasetSourceSQLite:
		dsn := target.DSN
		if dsn == "" {
			dsn = target.FilePath
		}
		if dsn == "" {
			return nil, fmt.Errorf("exporter/sqlite: filePath or dsn is required")
		}
		return sql.Open("sqlite", dsn)
	case domain.DatasetSourceMySQL:
		if target.DSN == "" {
			return nil, fmt.Errorf("exporter/mysql: dsn is required")
		}
		return sql.Open("mysql", target.DSN)
	case domain.DatasetSourcePostgres:
		if target.DSN == "" {
			return nil, fmt.Errorf("exporter/postgres: dsn is required")
		}
		return sql.Open("pgx", target.DSN)
	default:
		return nil, fmt.Errorf("exporter: unsupported SQL target %q", target.Type)
	}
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

func replaceSQLTable(ctx context.Context, db *sql.DB, kind domain.DatasetSourceKind, table string, columns []domain.Column, rows rowSource) error {
	if len(columns) == 0 {
		return fmt.Errorf("dataset has no columns")
	}
	if kind == domain.DatasetSourceMySQL {
		return replaceViaStaging(ctx, db, kind, table, columns, rows)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck

	quotedTable := quoteQualifiedIdent(table, identQuote(kind))
	if _, err := tx.ExecContext(ctx, "DROP TABLE IF EXISTS "+quotedTable); err != nil {
		return err
	}
	if err := createAndLoad(ctx, tx, kind, quotedTable, columns, rows); err != nil {
		return err
	}
	return tx.Commit()
}

// replaceViaStaging loads a uniquely named staging table next to the target,
// then swaps it in. MySQL's multi-table RENAME TABLE is atomic, so readers
// see either the old or the new table, and a failure before the swap leaves
// the old table untouched.
func replaceViaStaging(ctx context.Context, db *sql.DB, kind domain.DatasetSourceKind, table string, columns []domain.Column, rows rowSource) (err error) {
	q := identQuote(kind)
	suffix, err := randomSuffix()
	if err != nil {
		return err
	}
	schema, name := splitQualified(table)
	qualify := func(n string) string { return quoteQualifiedIdent(joinQualified(schema, n), q) }
	// MySQL identifiers are limited to 64 characters.
	chars := []rune(name)
	base := string(chars[:min(len(chars), 40)])
	target, staging, old := qualify(name), qualify(base+"__refinery_new_"+suffix), qualify(base+"__refinery_old_"+suffix)

	// Pin one connection so the session sees its own staging table.
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close() //nolint:errcheck
	swapped := false
	defer func() {
		if !swapped {
			if _, dropErr := conn.ExecContext(context.WithoutCancel(ctx), "DROP TABLE IF EXISTS "+staging); dropErr != nil {
				err = errors.Join(err, fmt.Errorf("drop staging table: %w", dropErr))
			}
		}
	}()

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// CREATE TABLE commits implicitly; the inserts that follow form the
	// transaction.
	if err := createAndLoad(ctx, tx, kind, staging, columns, rows); err != nil {
		tx.Rollback() //nolint:errcheck
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}

	var exists int
	check := `SELECT COUNT(*) FROM information_schema.tables WHERE table_name = ? AND table_schema = COALESCE(NULLIF(?, ''), DATABASE())`
	if err := conn.QueryRowContext(ctx, check, name, schema).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		if _, err := conn.ExecContext(ctx, "RENAME TABLE "+staging+" TO "+target); err != nil {
			return err
		}
		swapped = true
		return nil
	}
	if _, err := conn.ExecContext(ctx, "RENAME TABLE "+target+" TO "+old+", "+staging+" TO "+target); err != nil {
		return err
	}
	swapped = true
	if _, err := conn.ExecContext(context.WithoutCancel(ctx), "DROP TABLE IF EXISTS "+old); err != nil {
		return fmt.Errorf("table replaced, but the previous copy %s could not be dropped: %w", old, err)
	}
	return nil
}

// createAndLoad creates quotedTable and fills it with multi-row INSERTs.
func createAndLoad(ctx context.Context, tx *sql.Tx, kind domain.DatasetSourceKind, quotedTable string, columns []domain.Column, rows rowSource) error {
	q := identQuote(kind)
	colDefs := make([]string, len(columns))
	colNames := make([]string, len(columns))
	for i, col := range columns {
		colDefs[i] = quoteIdent(col.Name, q) + " " + columnSQLType(kind, col.Type)
		colNames[i] = quoteIdent(col.Name, q)
	}
	if _, err := tx.ExecContext(ctx,
		fmt.Sprintf("CREATE TABLE %s (%s)", quotedTable, strings.Join(colDefs, ", "))); err != nil {
		return err
	}
	batchRows := max(1, min(500, maxInsertParams/len(columns)))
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
			if stmt, err = tx.PrepareContext(ctx, prefix+valuesClause(kind, n, len(columns))); err != nil {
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
		for _, v := range values {
			args = append(args, exportValue(v))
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
func valuesClause(kind domain.DatasetSourceKind, n, width int) string {
	var b strings.Builder
	param := 1
	for r := 0; r < n; r++ {
		if r > 0 {
			b.WriteString(", ")
		}
		b.WriteByte('(')
		for c := 0; c < width; c++ {
			if c > 0 {
				b.WriteString(", ")
			}
			b.WriteString(placeholder(kind, param))
			param++
		}
		b.WriteByte(')')
	}
	return b.String()
}

func randomSuffix() (string, error) {
	buf := make([]byte, 4)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// splitQualified splits "schema.table" at its last dot.
func splitQualified(table string) (schema, name string) {
	table = strings.TrimSpace(table)
	if i := strings.LastIndex(table, "."); i >= 0 {
		return strings.TrimSpace(table[:i]), strings.TrimSpace(table[i+1:])
	}
	return "", table
}

func joinQualified(schema, name string) string {
	if schema == "" {
		return name
	}
	return schema + "." + name
}

// exportValue converts DuckDB scan values into types SQL drivers accept.
func exportValue(v any) any {
	switch t := v.(type) {
	case duckdbdriver.Decimal:
		return t.String()
	case *big.Int:
		return t.String()
	case []byte:
		// Keep each batched value independent of a source driver's scan buffer.
		return append([]byte(nil), t...)
	case map[string]any, []any:
		encoded, _ := json.Marshal(t)
		return string(encoded)
	}
	return v
}

func columnSQLType(kind domain.DatasetSourceKind, typ domain.ColumnType) string {
	switch kind {
	case domain.DatasetSourceMySQL:
		switch typ {
		case domain.ColumnTypeInteger:
			return "BIGINT"
		case domain.ColumnTypeFloat:
			return "DOUBLE"
		case domain.ColumnTypeBoolean:
			return "BOOLEAN"
		case domain.ColumnTypeDate:
			return "DATETIME"
		case domain.ColumnTypeJSON:
			return "JSON"
		default:
			return "TEXT"
		}
	case domain.DatasetSourcePostgres:
		switch typ {
		case domain.ColumnTypeInteger:
			return "BIGINT"
		case domain.ColumnTypeFloat:
			return "DOUBLE PRECISION"
		case domain.ColumnTypeBoolean:
			return "BOOLEAN"
		case domain.ColumnTypeDate:
			return "TIMESTAMP"
		case domain.ColumnTypeJSON:
			return "JSONB"
		default:
			return "TEXT"
		}
	default:
		switch typ {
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
}

func placeholder(kind domain.DatasetSourceKind, n int) string {
	if kind == domain.DatasetSourcePostgres {
		return fmt.Sprintf("$%d", n)
	}
	return "?"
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

func quoteIdent(name, quote string) string {
	return quote + strings.ReplaceAll(name, quote, quote+quote) + quote
}
