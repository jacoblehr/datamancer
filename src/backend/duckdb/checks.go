package duckdb

import (
	"fmt"
	"strconv"
	"strings"

	"refinery/src/backend/domain"
)

// CheckFailedPrefix starts the error of a failed check step, so callers can
// tell a data-quality failure from other errors.
const CheckFailedPrefix = "check failed: "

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
		tuple := "(" + strings.Join(quoted, ", ") + ")"
		if len(quoted) == 1 {
			tuple = quoted[0]
		}
		// Rows beyond the first of each key: the number of duplicates.
		violation = fmt.Sprintf("(SELECT count(*) - count(DISTINCT %s) FROM %s)", tuple, source)
		message = fmt.Sprintf("'%s' || %s || ' duplicate value(s) of %s'", CheckFailedPrefix, violation, escapeLiteral(strings.Join(keys, ", ")))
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
			CheckFailedPrefix, escapeLiteral(name), filled, strconv.FormatFloat(minPercent, 'f', -1, 64))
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
		message = fmt.Sprintf("'%s' || %s || ' rows, expected %s'", CheckFailedPrefix, count, strings.Join(expect, " and "))
	default:
		return "", fmt.Errorf("check: choose unique, not_null or row_count (got %q)", check)
	}
	return fmt.Sprintf("SELECT * FROM %s WHERE CASE WHEN %s THEN error(%s) ELSE true END", source, violation, message), nil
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
