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

// Staged-type inference reads every non-null value of a column (not a
// sample) and picks the first type that holds all of them exactly:
//
//   - BIGINT: integers without leading zeros that fit 64 bits.
//   - DECIMAL(p,s): plain decimals (-12.50) with at least one fractional
//     value, p ≤ 38. Exact, so money keeps its cents and its text.
//   - DOUBLE: other finite numbers (1e5, .5, +3) without leading zeros.
//   - BOOLEAN: true/false in any case.
//   - DATE: valid YYYY-MM-DD dates.
//   - TIMESTAMP: valid YYYY-MM-DD HH:MM[:SS[.ffffff]] (T or space). A column
//     where every value carries a UTC offset (Z, +02, -05:30) is converted to
//     UTC; a column mixing offset and plain times stays text.
//   - VARCHAR otherwise.
//
// Values that would lose information stay text: leading zeros ("00123"),
// integers too wide for BIGINT (long identifiers) and decimals wider than 38
// digits.
const (
	stagedInteger  = `^[+-]?(0|[1-9][0-9]*)$`
	stagedDigits   = `^[+-]?[0-9]+$`
	stagedDecimal  = `^-?(0|[1-9][0-9]*)(\.[0-9]+)?$`
	leadingZero    = `^[+-]?0[0-9]`
	stagedDate     = `^[0-9]{4}-[0-9]{2}-[0-9]{2}$`
	stagedTime     = `^[0-9]{4}-[0-9]{2}-[0-9]{2}[T ][0-9]{2}:[0-9]{2}(:[0-9]{2}(\.[0-9]{1,6})?)?`
	stagedZone     = `(Z|[+-][0-9]{2}(:?[0-9]{2})?)$`
	maxDecimalSize = 38
)

// inferenceChecks are the per-column aggregates TypedProjection evaluates, in
// the order their results are scanned.
func inferenceChecks(v string) []string {
	present := " FILTER (WHERE " + v + " IS NOT NULL)"
	all := func(condition string) string {
		return "coalesce(bool_and(" + condition + ")" + present + ", false)"
	}
	match := func(pattern string) string { return "regexp_full_match(" + v + ", " + quoteLiteral(pattern) + ")" }
	wideInteger := "(" + match(stagedDigits) + " AND TRY_CAST(" + v + " AS BIGINT) IS NULL)"
	unsigned := "ltrim(" + v + ", '-')"
	return []string{
		all(match(stagedInteger) + " AND TRY_CAST(" + v + " AS BIGINT) IS NOT NULL"),
		all(match(stagedDecimal)) + " AND coalesce(bool_or(contains(" + v + ", '.'))" + present + ", false)",
		"coalesce(max(length(split_part(" + unsigned + ", '.', 1)))" + present + ", 0)",
		"coalesce(max(length(split_part(" + v + ", '.', 2)))" + present + ", 0)",
		all(match(transform.NumberPattern) + " AND NOT regexp_matches(" + v + ", " + quoteLiteral(leadingZero) + ") AND NOT " + wideInteger +
			" AND isfinite(TRY_CAST(" + v + " AS DOUBLE))"),
		all("lower(" + v + ") IN ('true', 'false')"),
		all(match(stagedDate) + " AND TRY_CAST(" + v + " AS DATE) IS NOT NULL"),
		all(match(stagedTime+"$") + " AND TRY_CAST(" + v + " AS TIMESTAMP) IS NOT NULL"),
		all(match(stagedTime+stagedZone) + " AND TRY_CAST(" + v + " AS TIMESTAMP) IS NOT NULL"),
	}
}

// inferStagedType returns the DuckDB type for one column from its
// inferenceChecks results (see the rules above).
func inferStagedType(integer, decimal bool, intDigits, scale int64, double, boolean, date, timestamp, zoned bool) string {
	switch {
	case integer:
		return "BIGINT"
	case decimal && intDigits+scale <= maxDecimalSize:
		return fmt.Sprintf("DECIMAL(%d,%d)", max(intDigits+scale, 1), scale)
	case decimal:
		// Plain decimals too wide for DECIMAL would round as DOUBLE.
		return "VARCHAR"
	case double:
		return "DOUBLE"
	case boolean:
		return "BOOLEAN"
	case date:
		return "DATE"
	case timestamp, zoned:
		return "TIMESTAMP"
	}
	return "VARCHAR"
}

// TypedProjection selects a staged table's (or view's) VARCHAR columns cast
// to inferred types. It scans the whole relation once.
func (s *Store) TypedProjection(ctx context.Context, table string) (string, error) {
	return s.typedProjection(ctx, quoteIdent(table))
}

// typedProjection is TypedProjection over any relation (a quoted name or a
// table function call).
func (s *Store) typedProjection(ctx context.Context, relation string) (string, error) {
	columns, err := s.describeRaw(ctx, relation)
	if err != nil {
		return "", err
	}
	if len(columns) == 0 {
		return "SELECT * FROM " + relation, nil
	}
	const perColumn = 9
	checks := make([]string, 0, len(columns)*perColumn)
	for _, c := range columns {
		checks = append(checks, inferenceChecks(quoteIdent(c))...)
	}
	type result struct {
		integer, decimal, double, boolean, date, timestamp, zoned bool
		intDigits, scale                                          int64
	}
	results := make([]result, len(columns))
	pointers := make([]any, 0, len(checks))
	for i := range results {
		r := &results[i]
		pointers = append(pointers, &r.integer, &r.decimal, &r.intDigits, &r.scale, &r.double, &r.boolean, &r.date, &r.timestamp, &r.zoned)
	}
	if err := s.db.QueryRowContext(ctx, "SELECT "+strings.Join(checks, ", ")+" FROM "+relation).Scan(pointers...); err != nil {
		return "", fmt.Errorf("duckdb: infer staged types: %w", err)
	}
	selected := make([]string, len(columns))
	for i, c := range columns {
		v := quoteIdent(c)
		r := results[i]
		typ := inferStagedType(r.integer, r.decimal, r.intDigits, r.scale, r.double, r.boolean, r.date, r.timestamp, r.zoned)
		switch typ {
		case "VARCHAR":
			selected[i] = v
		case "BOOLEAN":
			selected[i] = "lower(" + v + ") = 'true' AS " + v
		default:
			selected[i] = "CAST(" + v + " AS " + typ + ") AS " + v
		}
	}
	return "SELECT " + strings.Join(selected, ", ") + " FROM " + relation, nil
}

func (s *Store) describeRaw(ctx context.Context, relation string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT column_name FROM (DESCRIBE SELECT * FROM "+relation+")")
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
