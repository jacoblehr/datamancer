package duckdb

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	duckdbdriver "github.com/marcboeker/go-duckdb"

	"datamancer/src/backend/transform"
)

// RowSource streams rows into StageRows.
type RowSource interface {
	Columns() []string
	Next() ([]any, error) // io.EOF after the last row
}

// SourceOrdinalColumn is persisted in imported snapshots and is intentionally
// omitted from Dataset.Columns. It gives compare a stable locator through
// reference projections without exposing implementation metadata to recipes.
const SourceOrdinalColumn = "__datamancer_source_ordinal"

// QuoteIdentifierForInternal is used by the server for generated snapshot
// relation names and reserved lineage columns.
func QuoteIdentifierForInternal(name string) string { return quoteIdent(name) }

// StageRows appends a stream into a new table of VARCHAR columns, rendering
// each value as text (StageText). DuckDB holds the table and spills it to its
// temporary directory under memory pressure, so the stream is never collected
// in Go. Use TypedProjection to read it back with inferred column types.
func (s *Store) StageRows(ctx context.Context, table string, source RowSource) error {
	columns := source.Columns()
	defs := make([]string, len(columns)+1)
	for i, c := range columns {
		if c == SourceOrdinalColumn {
			return fmt.Errorf("duckdb: staged source uses reserved column %q", SourceOrdinalColumn)
		}
		defs[i] = quoteIdent(c) + " VARCHAR"
	}
	defs[len(columns)] = quoteIdent(SourceOrdinalColumn) + " BIGINT"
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
		values := make([]driver.Value, len(columns)+1)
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
			for i := range min(len(columns), len(row)) {
				if text, ok := StageText(row[i]); ok {
					values[i] = text
				}
			}
			values[len(columns)] = int64(n)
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
	stagedDate     = `^[0-9]{4}-[0-9]{2}-[0-9]{2}$`
	stagedTime     = `^[0-9]{4}-[0-9]{2}-[0-9]{2}[T ][0-9]{2}:[0-9]{2}(:[0-9]{2}(\.[0-9]{1,6})?)?`
	stagedZone     = `(Z|[+-][0-9]{2}(:?[0-9]{2})?)$`
	maxDecimalSize = 38
)

// numericChecks returns, for a column whose values all cast to DOUBLE, the
// per-row tests (projected once, as p0, p1, … prefixed by alias) and the
// aggregates over them: integer, decimal, its integer digits and scale, and
// double. Only NumberPattern is a regular expression.
func numericChecks(v, alias string) (tests, aggregates []string) {
	name := func(n int) string { return alias + "_" + strconv.Itoa(n) }
	unsigned := "ltrim(" + v + ", '+-')"
	tests = []string{
		v + " IS NOT NULL", // 0 present
		"regexp_full_match(" + v + ", " + quoteLiteral(transform.NumberPattern) + ")", // 1 number
		// 2: a leading zero followed by a digit ("007", "-01.5"): kept as text.
		"starts_with(" + unsigned + ", '0') AND length(" + unsigned + ") > 1 AND substr(" + unsigned + ", 2, 1) BETWEEN '0' AND '9'",
		"contains(" + v + ", 'e') OR contains(" + v + ", 'E')", // 3 exponent
		"contains(" + v + ", '.')",                  // 4 point
		"TRY_CAST(" + v + " AS BIGINT) IS NOT NULL", // 5 fits BIGINT
		"starts_with(" + v + ", '+') OR starts_with(" + unsigned + ", '.') OR ends_with(" + v + ", '.')", // 6 non-canonical decimal
		"length(split_part(" + unsigned + ", '.', 1))",                                                   // 7 integer digits
		"length(split_part(" + v + ", '.', 2))",                                                          // 8 scale
		"isfinite(TRY_CAST(" + v + " AS DOUBLE))",                                                        // 9 finite
	}
	for i := range tests {
		tests[i] = "(" + tests[i] + ") AS " + name(i)
	}
	present := " FILTER (WHERE " + name(0) + ")"
	all := func(condition string) string { return "coalesce(bool_and(" + condition + ")" + present + ", false)" }
	number, zero, exponent, point, fits := name(1), name(2), name(3), name(4), name(5)
	digits := "NOT " + exponent + " AND NOT " + point
	aggregates = []string{
		all(number + " AND " + digits + " AND NOT " + zero + " AND " + fits),
		all(number+" AND NOT "+exponent+" AND NOT "+name(6)+" AND NOT "+zero) + " AND coalesce(bool_or(" + point + ")" + present + ", false)",
		"coalesce(max(" + name(7) + ")" + present + ", 0)",
		"coalesce(max(" + name(8) + ")" + present + ", 0)",
		all(number + " AND NOT " + zero + " AND NOT (" + digits + " AND NOT " + fits + ") AND " + name(9)),
	}
	return tests, aggregates
}

// temporalChecks is numericChecks for a column whose values all look like
// dates: date, plain timestamp, and timestamp with a UTC offset.
func temporalChecks(v, alias string) (tests, aggregates []string) {
	name := func(n int) string { return alias + "_" + strconv.Itoa(n) }
	match := func(pattern string) string { return "regexp_full_match(" + v + ", " + quoteLiteral(pattern) + ")" }
	tests = []string{
		v + " IS NOT NULL",
		match(stagedDate) + " AND TRY_CAST(" + v + " AS DATE) IS NOT NULL",
		match(stagedTime+"$") + " AND TRY_CAST(" + v + " AS TIMESTAMP) IS NOT NULL",
		match(stagedTime+stagedZone) + " AND TRY_CAST(" + v + " AS TIMESTAMP) IS NOT NULL",
	}
	for i := range tests {
		tests[i] = "(" + tests[i] + ") AS " + name(i)
	}
	present := " FILTER (WHERE " + name(0) + ")"
	for i := 1; i < len(tests); i++ {
		aggregates = append(aggregates, "coalesce(bool_and("+name(i)+")"+present+", false)")
	}
	return tests, aggregates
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
// to inferred types. It scans the relation once, and once more when some
// columns could be numbers, dates or times.
// TemporalProvenance reports source temporal semantics before VARCHAR staging
// is cast into DuckDB timestamps. Unknown/mixed values are deliberately not
// labeled, so callers can apply the conservative validation policy.
func (s *Store) TemporalProvenance(ctx context.Context, table string) map[string]string {
	columns, err := s.describeRaw(ctx, quoteIdent(table))
	if err != nil {
		return nil
	}
	out := map[string]string{}
	for _, column := range columns {
		if column == SourceOrdinalColumn {
			continue
		}
		v := quoteIdent(column)
		var date, naive, zoned bool
		query := "SELECT coalesce(bool_and(regexp_full_match(" + v + ", " + quoteLiteral(stagedDate) + ")), false), coalesce(bool_and(regexp_full_match(" + v + ", " + quoteLiteral(stagedTime+"$") + ")), false), coalesce(bool_and(regexp_full_match(" + v + ", " + quoteLiteral(stagedTime+stagedZone) + ")), false) FROM " + quoteIdent(table) + " WHERE " + v + " IS NOT NULL"
		if err := s.db.QueryRowContext(ctx, query).Scan(&date, &naive, &zoned); err != nil {
			continue
		}
		switch {
		case date:
			out[column] = "date"
		case zoned:
			out[column] = "timezone-aware"
		case naive:
			out[column] = "naive"
		}
	}
	return out
}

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
	columns = slices.DeleteFunc(columns, func(column string) bool { return column == SourceOrdinalColumn })
	if len(columns) == 0 {
		// The only physical column may be lineage metadata. Never expose it via
		// a SELECT * fallback.
		return "SELECT FROM " + relation, nil
	}
	// Phase 1 (cheap tests, one scan) finds the columns that could be typed:
	// every value casts to DOUBLE, or has the YYYY-MM-DD dashes of a date;
	// phase 2 runs the exact checks only on those. Text columns, usually the
	// majority, never pay for the regular expressions.
	type candidate struct{ present, numeric, temporal, boolean, integer int64 }
	phase1 := make([]string, 0, len(columns)*5)
	for _, c := range columns {
		if c == SourceOrdinalColumn {
			continue
		}
		v := quoteIdent(c)
		phase1 = append(phase1, "count("+v+")", "count(TRY_CAST("+v+" AS DOUBLE))",
			"count(*) FILTER (WHERE substr("+v+", 5, 1) = '-' AND substr("+v+", 8, 1) = '-')", "count(*) FILTER (WHERE lower("+v+") IN ('true', 'false'))",
			// Text that round-trips through BIGINT unchanged passes every integer rule.
			"count(*) FILTER (WHERE CAST(TRY_CAST("+v+" AS BIGINT) AS VARCHAR) = "+v+")")
	}
	candidates := make([]candidate, len(columns))
	pointers := make([]any, 0, len(phase1))
	for i := range candidates {
		if columns[i] == SourceOrdinalColumn {
			continue
		}
		c := &candidates[i]
		pointers = append(pointers, &c.present, &c.numeric, &c.temporal, &c.boolean, &c.integer)
	}
	if err := s.db.QueryRowContext(ctx, "SELECT "+strings.Join(phase1, ", ")+" FROM "+relation).Scan(pointers...); err != nil {
		return "", fmt.Errorf("duckdb: infer staged types: %w", err)
	}
	type result struct {
		integer, decimal, double, boolean, date, timestamp, zoned bool
		intDigits, scale                                          int64
	}
	results := make([]result, len(columns))
	var tests, checks []string
	pointers = pointers[:0]
	for i, c := range columns {
		if c == SourceOrdinalColumn {
			continue
		}
		cand, r := candidates[i], &results[i]
		if cand.present == 0 {
			continue
		}
		if cand.boolean == cand.present {
			r.boolean = true
			continue
		}
		if cand.integer == cand.present {
			r.integer = true
			continue
		}
		if cand.numeric == cand.present {
			t, a := numericChecks(quoteIdent(c), fmt.Sprintf("n%d", i))
			tests, checks = append(tests, t...), append(checks, a...)
			pointers = append(pointers, &r.integer, &r.decimal, &r.intDigits, &r.scale, &r.double)
		}
		if cand.temporal == cand.present {
			t, a := temporalChecks(quoteIdent(c), fmt.Sprintf("t%d", i))
			tests, checks = append(tests, t...), append(checks, a...)
			pointers = append(pointers, &r.date, &r.timestamp, &r.zoned)
		}
	}
	if len(checks) > 0 {
		query := "SELECT " + strings.Join(checks, ", ") + " FROM (SELECT " + strings.Join(tests, ", ") + " FROM " + relation + ")"
		if err := s.db.QueryRowContext(ctx, query).Scan(pointers...); err != nil {
			return "", fmt.Errorf("duckdb: infer staged types: %w", err)
		}
	}
	selected := make([]string, len(columns))
	for i, c := range columns {
		v := quoteIdent(c)
		r := results[i]
		if c == SourceOrdinalColumn {
			selected[i] = v
			continue
		}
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
