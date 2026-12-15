// Package exporter streams snapshot rows to files (StreamRows) and database
// tables (ExportSQL).
package exporter

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math/big"
	"refinery/src/backend/sqlident"
	"strings"

	"refinery/src/backend/domain"

	duckdbdriver "github.com/marcboeker/go-duckdb"

	_ "modernc.org/sqlite"
	"refinery/src/backend/dbvalue"
)

// ExportSQL replaces target.Table with rows streamed from a snapshot query.
// A failed export leaves the previous table intact: the table is replaced in
// one transaction.
func ExportSQL(ctx context.Context, columns []domain.Column, rows *sql.Rows, target domain.DatasetSource) error {
	if target.Table == "" {
		return fmt.Errorf("exporter/%s: table is required", target.Type)
	}
	db, err := openSQLTarget(target)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := replaceSQLTable(ctx, db, target.Table, columns, rows); err != nil {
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

func replaceSQLTable(ctx context.Context, db *sql.DB, table string, columns []domain.Column, rows rowSource) error {
	if len(columns) == 0 {
		return fmt.Errorf("dataset has no columns")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck

	quotedTable := sqlident.QuoteQualified(table)
	if _, err := tx.ExecContext(ctx, "DROP TABLE IF EXISTS "+quotedTable); err != nil {
		return err
	}
	if err := createAndLoad(ctx, tx, quotedTable, columns, rows); err != nil {
		return err
	}
	return tx.Commit()
}

// createAndLoad creates quotedTable and fills it with multi-row INSERTs.
func createAndLoad(ctx context.Context, tx *sql.Tx, quotedTable string, columns []domain.Column, rows rowSource) error {
	colDefs := make([]string, len(columns))
	colNames := make([]string, len(columns))
	for i, col := range columns {
		colDefs[i] = sqlident.Quote(col.Name) + " " + columnSQLType(col.Type)
		colNames[i] = sqlident.Quote(col.Name)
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
			if stmt, err = tx.PrepareContext(ctx, prefix+valuesClause(n, len(columns))); err != nil {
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
func valuesClause(n, width int) string {
	var b strings.Builder
	for r := 0; r < n; r++ {
		if r > 0 {
			b.WriteString(", ")
		}
		b.WriteByte('(')
		for c := 0; c < width; c++ {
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
func exportValue(v any) any {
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
	}
	return v
}

func columnSQLType(typ domain.ColumnType) string {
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
