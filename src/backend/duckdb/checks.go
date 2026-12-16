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
// Checks (params.check):
//   - unique: params.columns have no duplicate combinations (nulls count as values)
//   - not_null: params.column is filled in at least params.minPercent % of rows (default 100)
//   - row_count: the row count is within params.min and/or params.max
func assertSQL(source string, byName map[string]domain.Column, spec domain.TransformSpec) (string, error) {
	check, _ := spec.Params["check"].(string)
	var violation, message string
	switch check {
	case "unique":
		keys := stringList(spec.Params["columns"])
		if len(keys) == 0 {
			return "", fmt.Errorf("check unique: choose the key columns")
		}
		quoted := make([]string, len(keys))
		for i, name := range keys {
			if _, ok := byName[name]; !ok {
				return "", fmt.Errorf("check unique: column %q not found", name)
			}
			quoted[i] = quoteIdent(name)
		}
		// A boxed key treats NULL as a value even for a one-column key.
		tuple := "row(" + strings.Join(quoted, ", ") + ")"
		// Rows beyond the first of each key: the number of duplicates.
		violation = fmt.Sprintf("(SELECT count(*) - count(DISTINCT %s) FROM %s)", tuple, source)
		message = fmt.Sprintf("'%s' || %s || ' duplicate value(s) of %s'", checkFailedPrefix, violation, escapeLiteral(strings.Join(keys, ", "))) + " || ' (expected 0)'"
		violation += " > 0"
	case "not_null":
		name, _ := spec.Params["column"].(string)
		if _, ok := byName[name]; !ok {
			return "", fmt.Errorf("check not_null: column %q not found", name)
		}
		minPercent, err := percentParam(spec.Params["minPercent"], 100)
		if err != nil {
			return "", err
		}
		filled := fmt.Sprintf("(SELECT CASE WHEN count(*) = 0 THEN 100 ELSE 100.0 * count(%s) / count(*) END FROM %s)", quoteIdent(name), source)
		violation = fmt.Sprintf("%s < %s", filled, strconv.FormatFloat(minPercent, 'f', -1, 64))
		message = fmt.Sprintf("'%s%s is ' || round(%s, 1) || '%% filled in, below the required %s%%'",
			checkFailedPrefix, escapeLiteral(name), filled, strconv.FormatFloat(minPercent, 'f', -1, 64))
	case "row_count":
		count := "(SELECT count(*) FROM " + source + ")"
		var bounds []string
		var expect []string
		if v, ok, err := intLimit(spec.Params["min"], "min"); err != nil {
			return "", err
		} else if ok {
			bounds = append(bounds, fmt.Sprintf("%s < %d", count, v))
			expect = append(expect, fmt.Sprintf("at least %d", v))
		}
		if v, ok, err := intLimit(spec.Params["max"], "max"); err != nil {
			return "", err
		} else if ok {
			bounds = append(bounds, fmt.Sprintf("%s > %d", count, v))
			expect = append(expect, fmt.Sprintf("at most %d", v))
		}
		if len(bounds) == 0 {
			return "", fmt.Errorf("check row_count: set min, max or both")
		}
		violation = strings.Join(bounds, " OR ")
		message = fmt.Sprintf("'%s' || %s || ' rows, expected %s'", checkFailedPrefix, count, strings.Join(expect, " and "))
	default:
		return "", fmt.Errorf("check: choose unique, not_null or row_count (got %q)", check)
	}
	return fmt.Sprintf("SELECT * FROM %s WHERE CASE WHEN %s THEN error(%s) ELSE true END", source, violation, message), nil
}

// CheckFailureRows returns only one-based row positions, never cell values.
// Null-fill failures identify the missing rows; uniqueness identifies each
// repeated key beyond its first occurrence. Row-count checks have no sample.
func (s *Store) CheckFailureRows(ctx context.Context, path string, check domain.RunCheckFailure) ([]int64, error) {
	columns := make([]string, len(check.Columns))
	for i, name := range check.Columns {
		columns[i] = quoteIdent(name)
	}
	var sql string
	switch {
	case check.Check == "not_null" && len(columns) == 1:
		sql = "SELECT pos FROM (SELECT row_number() OVER () AS pos, " + columns[0] + " IS NULL AS invalid FROM read_parquet(?)) WHERE invalid ORDER BY pos LIMIT 10"
	case check.Check == "unique" && len(columns) > 0:
		keys := make([]string, len(columns))
		for i := range columns {
			keys[i] = fmt.Sprintf("key_%d", i)
			columns[i] += " AS " + keys[i]
		}
		sql = "WITH numbered AS (SELECT row_number() OVER () AS pos," + strings.Join(columns, ",") + " FROM read_parquet(?)) " +
			"SELECT pos FROM (SELECT pos,row_number() OVER (PARTITION BY " + strings.Join(keys, ",") + " ORDER BY pos) AS occurrence FROM numbered) WHERE occurrence > 1 ORDER BY pos LIMIT 10"
	default:
		return []int64{}, nil
	}
	rows, err := s.db.QueryContext(ctx, sql, path)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []int64{}
	for rows.Next() {
		var row int64
		if err := rows.Scan(&row); err != nil {
			return nil, err
		}
		list = append(list, row)
	}
	return list, rows.Err()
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
