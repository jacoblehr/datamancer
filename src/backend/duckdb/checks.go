package duckdb

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	goduckdb "github.com/marcboeker/go-duckdb"

	"datamancer/src/backend/domain"
)

const checkFailedPrefix = "check failed: "

// blankPattern matches text made only of whitespace, control characters and
// invisible format characters (zero-width space, word joiner, byte order mark).
const blankPattern = `[\s\p{Z}\p{Cc}\x{200B}\x{2060}\x{FEFF}]*`

// CheckError reports a data-quality check violation rather than a failure to run the check.
type CheckError struct {
	Summary string
}

func (e *CheckError) Error() string { return checkFailedPrefix + e.Summary }

// snapshotCheckError decodes the message raised by assertSQL's error() during COPY.
func snapshotCheckError(err error) *CheckError {
	var engineErr *goduckdb.Error
	if errors.As(err, &engineErr) && engineErr.Type == goduckdb.ErrorTypeInvalidInput {
		if summary, ok := strings.CutPrefix(engineErr.Msg, "Invalid Input Error: "+checkFailedPrefix); ok {
			return &CheckError{Summary: summary}
		}
	}
	return nil
}

// assertSQL passes the data through unchanged, but executing it raises
// "check failed: …" when the check is violated (DuckDB's error()). The check
// is one uncorrelated subquery, evaluated once per execution.
//
// assertCheck is a validated assert step.
type assertCheck struct {
	check      string   // unique, not_null, nonblank or row_count
	columns    []string // unique: the key columns
	column     string   // not_null and nonblank: the column
	minPercent float64  // not_null: the required fill percentage
	min, max   *int64   // row_count: the bounds; at least one is set
}

// parseAssert reads an assert step's params.
func parseAssert(spec domain.TransformSpec) (assertCheck, error) {
	a := assertCheck{}
	a.check, _ = spec.Params["check"].(string)
	switch a.check {
	case "unique":
		if a.columns = stringList(spec.Params["columns"]); len(a.columns) == 0 {
			return a, fmt.Errorf("check unique: choose the key columns")
		}
	case "not_null":
		if a.column, _ = spec.Params["column"].(string); a.column == "" {
			return a, fmt.Errorf("check not_null: choose a column")
		}
		var err error
		if a.minPercent, err = percentParam(spec.Params["minPercent"], 100); err != nil {
			return a, err
		}
	case "nonblank":
		if a.column, _ = spec.Params["column"].(string); a.column == "" {
			return a, fmt.Errorf("check nonblank: choose a column")
		}
	case "row_count":
		for _, bound := range []struct {
			name string
			dst  **int64
		}{{"min", &a.min}, {"max", &a.max}} {
			v, ok, err := intLimit(spec.Params[bound.name], bound.name)
			if err != nil {
				return a, err
			}
			if ok {
				*bound.dst = &v
			}
		}
		if a.min == nil && a.max == nil {
			return a, fmt.Errorf("check row_count: set min, max or both")
		}
	default:
		return a, fmt.Errorf("check: choose unique, not_null, nonblank or row_count (got %q)", a.check)
	}
	return a, nil
}

// blankSQL is true when a column value is null, empty or whitespace-only.
func blankSQL(column string) string {
	ref := quoteIdent(column)
	return fmt.Sprintf("(%s IS NULL OR regexp_full_match(CAST(%s AS VARCHAR), '%s'))", ref, ref, blankPattern)
}

// assertSQL passes the data through unchanged, but executing it raises
// "check failed: …" when the check is violated (DuckDB's error()). The check
// is one uncorrelated subquery, evaluated once per execution.
//
// Checks (params.check):
//   - unique: params.columns have no duplicate combinations (nulls count as values)
//   - not_null: params.column is filled in at least params.minPercent % of rows (default 100)
//   - nonblank: params.column has no null, empty or whitespace-only value
//   - row_count: the row count is within params.min and/or params.max
func assertSQL(source string, byName map[string]domain.Column, spec domain.TransformSpec) (string, error) {
	a, err := parseAssert(spec)
	if err != nil {
		return "", err
	}
	// SQL is built from column.Name, the dataset's own spelling, and never from
	// the names in the request.
	var violation, message string
	switch a.check {
	case "unique":
		quoted := make([]string, len(a.columns))
		names := make([]string, len(a.columns))
		for i, name := range a.columns {
			column, ok := byName[name]
			if !ok {
				return "", fmt.Errorf("check unique: column %q not found", name)
			}
			names[i] = column.Name
			quoted[i] = quoteIdent(column.Name)
		}
		// A boxed key treats NULL as a value even for a one-column key.
		tuple := "row(" + strings.Join(quoted, ", ") + ")"
		// Rows beyond the first of each key: the number of duplicates.
		violation = fmt.Sprintf("(SELECT count(*) - count(DISTINCT %s) FROM %s)", tuple, source)
		message = fmt.Sprintf("'%s' || %s || ' duplicate value(s) of %s'", checkFailedPrefix, violation, escapeLiteral(strings.Join(names, ", "))) + " || ' (expected 0)'"
		violation += " > 0"
	case "not_null":
		column, ok := byName[a.column]
		if !ok {
			return "", fmt.Errorf("check not_null: column %q not found", a.column)
		}
		percent := strconv.FormatFloat(a.minPercent, 'f', -1, 64)
		filled := fmt.Sprintf("(SELECT CASE WHEN count(*) = 0 THEN 100 ELSE 100.0 * count(%s) / count(*) END FROM %s)", quoteIdent(column.Name), source)
		violation = fmt.Sprintf("%s < %s", filled, percent)
		message = fmt.Sprintf("'%s%s is ' || round(%s, 1) || '%% filled in, below the required %s%%'",
			checkFailedPrefix, escapeLiteral(column.Name), filled, percent)
	case "nonblank":
		column, ok := byName[a.column]
		if !ok {
			return "", fmt.Errorf("check nonblank: column %q not found", a.column)
		}
		blanks := fmt.Sprintf("(SELECT count(*) FROM %s WHERE %s)", source, blankSQL(column.Name))
		violation = blanks + " > 0"
		message = fmt.Sprintf("'%s' || %s || ' blank value(s) of %s (empty, spaces or null)'", checkFailedPrefix, blanks, escapeLiteral(column.Name))
	case "row_count":
		count := "(SELECT count(*) FROM " + source + ")"
		var bounds, expect []string
		if a.min != nil {
			bounds = append(bounds, fmt.Sprintf("%s < %d", count, *a.min))
			expect = append(expect, fmt.Sprintf("at least %d", *a.min))
		}
		if a.max != nil {
			bounds = append(bounds, fmt.Sprintf("%s > %d", count, *a.max))
			expect = append(expect, fmt.Sprintf("at most %d", *a.max))
		}
		violation = strings.Join(bounds, " OR ")
		message = fmt.Sprintf("'%s' || %s || ' rows, expected %s'", checkFailedPrefix, count, strings.Join(expect, " and "))
	}
	return fmt.Sprintf("SELECT * FROM %s WHERE CASE WHEN %s THEN error(%s) ELSE true END", source, violation, message), nil
}

// CheckFailureOf names the rows an assert step's check reads: the key columns
// of unique, or the one column of not_null and nonblank.
func CheckFailureOf(spec domain.TransformSpec) domain.RunCheckFailure {
	check, _ := spec.Params["check"].(string)
	out := domain.RunCheckFailure{Check: check}
	switch check {
	case "unique":
		out.Columns = stringList(spec.Params["columns"])
	case "not_null", "nonblank":
		if col, _ := spec.Params["column"].(string); col != "" {
			out.Columns = []string{col}
		}
	}
	return out
}

// flaggedQuery yields one row per snapshot row with pos (one-based) and invalid
// (the row fails the check). It is false for checks that have no rows.
// unique flags every member of a duplicate group, twins included.
func flaggedQuery(check domain.RunCheckFailure) (string, bool) {
	columns := make([]string, len(check.Columns))
	for i, name := range check.Columns {
		columns[i] = quoteIdent(name)
	}
	switch {
	case (check.Check == "not_null" || check.Check == "nonblank") && len(columns) == 1:
		invalid := columns[0] + " IS NULL"
		if check.Check == "nonblank" {
			invalid = blankSQL(check.Columns[0])
		}
		return "SELECT row_number() OVER () AS pos, 0 AS ord, " + invalid + " AS invalid FROM read_parquet(?)", true
	case check.Check == "unique" && len(columns) > 0:
		return "SELECT pos, min(pos) OVER keys AS ord, count(*) OVER keys > 1 AS invalid " +
			"FROM (SELECT row_number() OVER () AS pos, " + strings.Join(columns, ", ") + " FROM read_parquet(?)) " +
			"WINDOW keys AS (PARTITION BY " + strings.Join(columns, ", ") + ")", true
	}
	return "", false
}

// flaggedSnapshotQuery is flaggedQuery for the snapshot at path. The check's
// column names come from a request or a stored run, so each must name a column
// of the snapshot, and the SQL is built from the snapshot's spelling of it.
func (s *Store) flaggedSnapshotQuery(ctx context.Context, path string, check domain.RunCheckFailure) (string, bool, error) {
	if _, ok := flaggedQuery(check); !ok {
		return "", false, nil
	}
	stored, err := s.snapshotColumns(ctx, path)
	if err != nil {
		return "", false, err
	}
	columns := make([]string, len(check.Columns))
	for i, name := range check.Columns {
		if columns[i], err = columnAsStored(stored, name); err != nil {
			return "", false, fmt.Errorf("check %s: %w", check.Check, err)
		}
	}
	// A new value, so that none of the given names can reach the query.
	flagged, ok := flaggedQuery(domain.RunCheckFailure{Check: check.Check, Columns: columns})
	return flagged, ok, nil
}

// CheckFailureCount returns how many snapshot rows fail the check. Row-count
// checks and checks without columns have no rows to count and return 0.
func (s *Store) CheckFailureCount(ctx context.Context, path string, check domain.RunCheckFailure) (int64, error) {
	flagged, ok, err := s.flaggedSnapshotQuery(ctx, path, check)
	if err != nil || !ok {
		return 0, err
	}
	var total int64
	err = s.db.QueryRowContext(ctx, "SELECT count(*) FROM ("+flagged+") f WHERE f.invalid", path).Scan(&total)
	return total, err
}

// CheckFailureRows returns one page of one-based row positions that fail the
// check, plus the total number of failing rows. They are in snapshot order,
// except that rows sharing a unique key stay together, in the order of the
// first. It never returns cell values.
func (s *Store) CheckFailureRows(ctx context.Context, path string, check domain.RunCheckFailure, offset, limit int64) ([]int64, int64, error) {
	total, err := s.CheckFailureCount(ctx, path, check)
	if err != nil {
		return nil, 0, err
	}
	list := []int64{}
	if total == 0 || limit <= 0 {
		return list, total, nil
	}
	flagged, _, err := s.flaggedSnapshotQuery(ctx, path, check)
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.db.QueryContext(ctx, "SELECT f.pos FROM ("+flagged+") f WHERE f.invalid ORDER BY f.ord, f.pos LIMIT ? OFFSET ?", path, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var row int64
		if err := rows.Scan(&row); err != nil {
			return nil, 0, err
		}
		list = append(list, row)
	}
	return list, total, rows.Err()
}

// SnapshotRows returns the snapshot rows at the given one-based positions, as
// CheckFailureRows numbers them, in the given order.
func (s *Store) SnapshotRows(ctx context.Context, path string, columns []domain.Column, positions []int64, maxValueBytes int64) ([]domain.Row, error) {
	if len(positions) == 0 {
		return []domain.Row{}, nil
	}
	plan, err := planGridQuery(path, columns, GridQuery{})
	if err != nil {
		return nil, err
	}
	// The affected-rows scan, which stays within the memory budget.
	plan.base = numberedScan(plan.rowColumn)
	indexes := make([]int64, len(positions))
	for i, position := range positions {
		indexes[i] = position - 1
	}
	return s.fetchGridRows(ctx, plan, indexes, maxValueBytes)
}

// CheckPreview is a rule's result on the whole input, shown before it is saved.
type CheckPreview struct {
	Passes  bool     `json:"passes"`
	Summary string   `json:"summary,omitempty"`
	Check   string   `json:"check"`
	Columns []string `json:"columns,omitempty"`
	// Rows counts the failing rows; row-count rules have no row list.
	Rows int64 `json:"rows"`
}

// previewCheck runs an assert's check over the whole input. A violated rule
// returns its result rather than an error, so the rule can still be saved.
func (s *Store) previewCheck(ctx context.Context, input *domain.Dataset, spec domain.TransformSpec) (*CheckPreview, error) {
	// Built here from assertSQL alone, so no other step's SQL can reach this query.
	byName := make(map[string]domain.Column, len(input.Columns))
	for _, column := range filterPublicColumns(input.Columns) {
		byName[column.Name] = column
	}
	query, err := assertSQL(SnapshotSource(input.SnapshotPath), byName, spec)
	if err != nil {
		return nil, err
	}
	var passing int64
	err = s.db.QueryRowContext(ctx, "SELECT count(*) FROM ("+query+")").Scan(&passing)
	if err == nil {
		return &CheckPreview{Passes: true, Check: CheckFailureOf(spec).Check}, nil
	}
	failure := snapshotCheckError(err)
	if failure == nil {
		return nil, fmt.Errorf("check: %w", err)
	}
	check := CheckFailureOf(spec)
	out := &CheckPreview{Summary: failure.Summary, Check: check.Check, Columns: check.Columns}
	if out.Rows, err = s.CheckFailureCount(ctx, input.SnapshotPath, check); err != nil {
		return nil, fmt.Errorf("check: count failing rows: %w", err)
	}
	return out, nil
}

func escapeLiteral(s string) string { return strings.ReplaceAll(s, "'", "''") }

// percentParam reads a percentage (0–100) given as a number or text.
func percentParam(value any, fallback float64) (float64, error) {
	if value == nil || value == "" {
		return fallback, nil
	}
	var f float64
	switch v := value.(type) {
	case float64:
		f = v
	case int:
		f = float64(v)
	case int64:
		f = float64(v)
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(v, "%")), 64)
		if err != nil {
			return 0, fmt.Errorf("check not_null: minPercent must be a number")
		}
		f = parsed
	default:
		return 0, fmt.Errorf("check not_null: minPercent must be a number")
	}
	if f < 0 || f > 100 {
		return 0, fmt.Errorf("check not_null: minPercent must be between 0 and 100")
	}
	return f, nil
}

// intLimit reads an optional non-negative integer bound.
func intLimit(value any, name string) (int64, bool, error) {
	switch v := value.(type) {
	case nil:
		return 0, false, nil
	case string:
		if strings.TrimSpace(v) == "" {
			return 0, false, nil
		}
		n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		if err != nil || n < 0 {
			return 0, false, fmt.Errorf("check row_count: %s must be a whole number", name)
		}
		return n, true, nil
	case float64:
		if v < 0 || v != float64(int64(v)) {
			return 0, false, fmt.Errorf("check row_count: %s must be a whole number", name)
		}
		return int64(v), true, nil
	case int:
		return int64(v), v >= 0, nil
	case int64:
		return v, v >= 0, nil
	}
	return 0, false, fmt.Errorf("check row_count: %s must be a whole number", name)
}
