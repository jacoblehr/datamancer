package exporter

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"datamancer/src/backend/dbvalue"

	duckdbdriver "github.com/marcboeker/go-duckdb"
)

// FindingsColumns is the stable public FND-01 projection. The normalized
// composite key is represented as a JSON array so key arity does not change
// the export schema.
var FindingsColumns = []string{
	"category", "field_result", "key", "expected_raw_key", "actual_raw_key",
	"field", "expected", "actual", "expected_type", "actual_type", "delta",
	"tolerance", "reason", "row_count", "expected_row_ids", "actual_row_ids",
}

var findingsFixed = map[string]bool{
	"category": true, "field_result": true, "expected_raw_key": true, "actual_raw_key": true,
	"field": true, "expected": true, "actual": true, "expected_type": true, "actual_type": true,
	"delta": true, "tolerance": true, "reason": true, "row_count": true,
	"expected_row_ids": true, "actual_row_ids": true,
}

type findingValue struct {
	Category       any `json:"category"`
	FieldResult    any `json:"field_result"`
	Key            any `json:"key"`
	ExpectedRawKey any `json:"expected_raw_key"`
	ActualRawKey   any `json:"actual_raw_key"`
	Field          any `json:"field"`
	Expected       any `json:"expected"`
	Actual         any `json:"actual"`
	ExpectedType   any `json:"expected_type"`
	ActualType     any `json:"actual_type"`
	Delta          any `json:"delta"`
	Tolerance      any `json:"tolerance"`
	Reason         any `json:"reason"`
	RowCount       any `json:"row_count"`
	ExpectedRowIDs any `json:"expected_row_ids"`
	ActualRowIDs   any `json:"actual_row_ids"`
}

func canonicalFindingValue(value any, dbType string) any {
	if value == nil {
		return nil
	}
	switch v := value.(type) {
	case duckdbdriver.Decimal:
		return dbvalue.DecimalText(v)
	case time.Time:
		upper := strings.ToUpper(dbType)
		if upper == "DATE" {
			return v.Format("2006-01-02")
		}
		if strings.Contains(upper, "TZ") || strings.Contains(upper, "TIME ZONE") {
			return v.UTC().Format("2006-01-02 15:04:05.999999Z")
		}
		return v.Format("2006-01-02 15:04:05.999999")
	case []byte:
		var decoded any
		if json.Unmarshal(v, &decoded) == nil {
			return canonicalFindingJSON(decoded)
		}
		return string(v)
	default:
		return canonicalFindingJSON(v)
	}
}

func canonicalFindingJSON(value any) any {
	switch v := value.(type) {
	case []any:
		out := make([]any, len(v))
		for i := range v {
			out[i] = canonicalFindingJSON(v[i])
		}
		return out
	case []string:
		out := append([]string(nil), v...)
		sort.Strings(out)
		return out
	case map[string]any:
		return v
	default:
		return value
	}
}

func findingText(value any) string {
	if value == nil {
		return ""
	}
	if b, ok := value.([]byte); ok {
		return string(b)
	}
	if s, ok := value.(string); ok {
		return s
	}
	b, err := json.Marshal(value)
	if err == nil {
		return string(b)
	}
	return fmt.Sprint(value)
}

func findingRow(columns []string, types []string, values []any) findingValue {
	row := map[string]any{}
	key := []any{}
	for i, name := range columns {
		v := canonicalFindingValue(values[i], types[i])
		row[name] = v
		if !findingsFixed[name] {
			key = append(key, v)
		}
	}
	return findingValue{row["category"], row["field_result"], key, row["expected_raw_key"], row["actual_raw_key"], row["field"], row["expected"], row["actual"], row["expected_type"], row["actual_type"], row["delta"], row["tolerance"], row["reason"], row["row_count"], sortedIDs(row["expected_row_ids"]), sortedIDs(row["actual_row_ids"])}
}

func sortedIDs(value any) any {
	var ids []string
	switch v := value.(type) {
	case []string:
		ids = append(ids, v...)
	case []any:
		for _, x := range v {
			ids = append(ids, findingText(x))
		}
	}
	if ids == nil {
		return value
	}
	sort.Strings(ids)
	return ids
}

// StreamFindings writes every row as canonical CSV or newline-delimited JSON.
func StreamFindings(ctx context.Context, rows *sql.Rows, format string, output io.Writer) error {
	columns, err := rows.Columns()
	if err != nil {
		return err
	}
	ct, err := rows.ColumnTypes()
	if err != nil {
		return err
	}
	types := make([]string, len(ct))
	for i := range ct {
		types[i] = strings.ToUpper(ct[i].DatabaseTypeName())
	}
	var csvw *csv.Writer
	if format == ".csv" {
		csvw = csv.NewWriter(output)
		if err := csvw.Write(FindingsColumns); err != nil {
			return err
		}
	} else if format != ".json" {
		return fmt.Errorf("unsupported findings format %q", format)
	}
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return err
		}
		values := make([]any, len(columns))
		ptrs := make([]any, len(values))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return err
		}
		f := findingRow(columns, types, values)
		if format == ".csv" {
			record := []string{findingText(f.Category), findingText(f.FieldResult), findingText(f.Key), findingText(f.ExpectedRawKey), findingText(f.ActualRawKey), findingText(f.Field), findingText(f.Expected), findingText(f.Actual), findingText(f.ExpectedType), findingText(f.ActualType), findingText(f.Delta), findingText(f.Tolerance), findingText(f.Reason), findingText(f.RowCount), findingText(f.ExpectedRowIDs), findingText(f.ActualRowIDs)}
			if err := csvw.Write(record); err != nil {
				return err
			}
		} else {
			b, err := json.Marshal(f)
			if err != nil {
				return err
			}
			if _, err := output.Write(append(b, '\n')); err != nil {
				return err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if csvw != nil {
		csvw.Flush()
		return csvw.Error()
	}
	return nil
}
