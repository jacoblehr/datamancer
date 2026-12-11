// Package exporter streams snapshot rows to files (StreamRows) and database
// tables (ExportSQL).
package exporter

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"

	"refinery/src/backend/domain"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	duckdbdriver "github.com/marcboeker/go-duckdb"
	_ "modernc.org/sqlite"
)

// ExportSQL replaces target.Table with rows streamed from a snapshot query,
// in one transaction, so a failed export leaves the previous table intact.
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

func replaceSQLTable(ctx context.Context, db *sql.DB, kind domain.DatasetSourceKind, table string, columns []domain.Column, rows *sql.Rows) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	q := identQuote(kind)
	quotedTable := quoteQualifiedIdent(table, q)
	if _, err := tx.ExecContext(ctx, "DROP TABLE IF EXISTS "+quotedTable); err != nil {
		return err
	}
	if len(columns) == 0 {
		return fmt.Errorf("dataset has no columns")
	}
	colDefs := make([]string, len(columns))
	placeholders := make([]string, len(columns))
	colNames := make([]string, len(columns))
	for i, col := range columns {
		colDefs[i] = quoteIdent(col.Name, q) + " " + columnSQLType(kind, col.Type)
		placeholders[i] = placeholder(kind, i+1)
		colNames[i] = quoteIdent(col.Name, q)
	}
	if _, err := tx.ExecContext(ctx,
		fmt.Sprintf("CREATE TABLE %s (%s)", quotedTable, strings.Join(colDefs, ", "))); err != nil {
		return err
	}
	insert, err := tx.PrepareContext(ctx, fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
		quotedTable, strings.Join(colNames, ", "), strings.Join(placeholders, ", ")))
	if err != nil {
		return err
	}
	defer insert.Close()
	values := make([]any, len(columns))
	pointers := make([]any, len(columns))
	for i := range values {
		pointers[i] = &values[i]
	}
	for rows.Next() {
		if err := rows.Scan(pointers...); err != nil {
			return err
		}
		args := make([]any, len(values))
		for i, v := range values {
			args[i] = exportValue(v)
		}
		if _, err := insert.ExecContext(ctx, args...); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return tx.Commit()
}

// exportValue converts DuckDB scan values into types SQL drivers accept.
func exportValue(v any) any {
	switch t := v.(type) {
	case duckdbdriver.Decimal:
		return t.String()
	case *big.Int:
		return t.String()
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
