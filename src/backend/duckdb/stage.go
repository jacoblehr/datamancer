package duckdb

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	duckdbdriver "github.com/marcboeker/go-duckdb"

	"refinery/src/backend/transform"
)

// RowSource streams rows into StageRows.
type RowSource interface {
	Columns() []string
	Next() ([]any, error) // io.EOF after the last row
}

// StageRows appends a stream into a new table of VARCHAR columns, rendering
// each value as text (StageText). DuckDB holds the table and spills it to its
// temporary directory under memory pressure, so the stream is never collected
// in Go. Use TypedProjection to read it back with inferred column types.
func (s *Store) StageRows(ctx context.Context, table string, source RowSource) error {
	columns := source.Columns()
	defs := make([]string, len(columns))
	for i, c := range columns {
		defs[i] = quoteIdent(c) + " VARCHAR"
	}
	if len(defs) == 0 {
		defs = []string{quoteIdent("column_1") + " VARCHAR"}
	}
	if err := s.ExecSQL(ctx, "CREATE TABLE "+quoteIdent(table)+" ("+strings.Join(defs, ", ")+")"); err != nil {
		return fmt.Errorf("duckdb: stage %q: %w", table, err)
	}
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	return conn.Raw(func(raw any) (err error) {
		appender, err := duckdbdriver.NewAppenderFromConn(raw.(driver.Conn), "", table)
		if err != nil {
			return fmt.Errorf("duckdb: stage %q: %w", table, err)
		}
		defer func() {
			// Close flushes buffered rows. Keep the primary error if staging failed.
			if closeErr := appender.Close(); err == nil {
				err = closeErr
			}
		}()
		values := make([]driver.Value, max(len(columns), 1))
		for n := 0; ; n++ {
			if n%1024 == 0 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			row, err := source.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return err
			}
			clear(values)
			for i := range min(len(values), len(row)) {
				if text, ok := StageText(row[i]); ok {
					values[i] = text
				}
			}
			if err := appender.AppendRow(values...); err != nil {
				return fmt.Errorf("duckdb: stage %q: %w", table, err)
			}
		}
		return nil
	})
}

// StageText renders a Go value as staged text; ok is false for nil.
func StageText(v any) (string, bool) {
	switch t := v.(type) {
	case nil:
		return "", false
	case string:
		return t, true
	case []byte:
		return string(t), true
	case time.Time:
		return t.Format(time.RFC3339Nano), true
	case float64:
		return strconv.FormatFloat(t, 'g', -1, 64), true
	default:
		return fmt.Sprint(t), true
	}
}

// Staged-type inference, applied to every non-null value of a column:
// BIGINT if all are integers without leading zeros that fit; DOUBLE if all
// are finite NumberPattern values without leading zeros; BOOLEAN if all are
// true/false (any case); DATE if all are valid YYYY-MM-DD dates; else VARCHAR.
// Leading zeros stay text so identifiers like "00123" keep them.
const (
	stagedInteger = `^[+-]?(0|[1-9][0-9]*)$`
	leadingZero   = `^[+-]?0[0-9]`
	stagedDate    = `^[0-9]{4}-[0-9]{2}-[0-9]{2}$`
)

// TypedProjection selects a staged table's columns cast to inferred types.
func (s *Store) TypedProjection(ctx context.Context, table string) (string, error) {
	columns, err := s.describeRaw(ctx, table)
	if err != nil {
		return "", err
	}
	if len(columns) == 0 {
		return "SELECT * FROM " + quoteIdent(table), nil
	}
	checks := make([]string, 0, len(columns)*4)
	for _, c := range columns {
		v := quoteIdent(c)
		present := " FILTER (WHERE " + v + " IS NOT NULL)"
		checks = append(checks,
			"coalesce(bool_and(regexp_full_match("+v+", "+quoteLiteral(stagedInteger)+") AND TRY_CAST("+v+" AS BIGINT) IS NOT NULL)"+present+", false)",
			"coalesce(bool_and(regexp_full_match("+v+", "+quoteLiteral(transform.NumberPattern)+") AND NOT regexp_matches("+v+", "+quoteLiteral(leadingZero)+") AND isfinite(TRY_CAST("+v+" AS DOUBLE)))"+present+", false)",
			"coalesce(bool_and(lower("+v+") IN ('true', 'false'))"+present+", false)",
			"coalesce(bool_and(regexp_full_match("+v+", "+quoteLiteral(stagedDate)+") AND TRY_CAST("+v+" AS DATE) IS NOT NULL)"+present+", false)",
		)
	}
	results := make([]bool, len(checks))
	pointers := make([]any, len(checks))
	for i := range results {
		pointers[i] = &results[i]
	}
	if err := s.db.QueryRowContext(ctx, "SELECT "+strings.Join(checks, ", ")+" FROM "+quoteIdent(table)).Scan(pointers...); err != nil {
		return "", fmt.Errorf("duckdb: infer staged types: %w", err)
	}
	selected := make([]string, len(columns))
	for i, c := range columns {
		v := quoteIdent(c)
		typ := "VARCHAR"
		switch {
		case results[i*4]:
			typ = "BIGINT"
		case results[i*4+1]:
			typ = "DOUBLE"
		case results[i*4+2]:
			typ = "BOOLEAN"
		case results[i*4+3]:
			typ = "DATE"
		}
		if typ == "BOOLEAN" {
			selected[i] = "lower(" + v + ") = 'true' AS " + v
		} else {
			selected[i] = "CAST(" + v + " AS " + typ + ") AS " + v
		}
	}
	return "SELECT " + strings.Join(selected, ", ") + " FROM " + quoteIdent(table), nil
}

func (s *Store) describeRaw(ctx context.Context, table string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT column_name FROM (DESCRIBE "+quoteIdent(table)+")")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}
