// Package reference holds plain in-memory models of operations the product
// runs only in DuckDB. Nothing in the product imports it: parity tests run
// the same inputs through both and require identical results.
package reference

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/transform"

	"github.com/google/uuid"
)

// Apply is the in-memory reference for operations with a parity model.
// It returns a new dataset without mutating the input.
// If spec.Columns is non-empty, the same op is applied to each column in-place
// (OutputColumn is ignored for multi-column transforms).
func Apply(ds *domain.Dataset, spec domain.TransformSpec) (*domain.Dataset, error) {
	if spec.Op == domain.OpSQL || spec.Op == domain.OpJoin || spec.Op == domain.OpUnion || spec.Op == domain.OpReplaceFromInput ||
		spec.Op == domain.OpDerived || spec.Op == domain.OpFilterRows || shapeOp(spec.Op) {
		return nil, fmt.Errorf("transform: %s steps run only in DuckDB", spec.Op)
	}
	if err := transform.ValidateOperation(spec.Op); err != nil {
		return nil, err
	}

	// Row-level ops operate on the whole dataset, not per-cell.
	switch spec.Op {
	case domain.OpDedupRows:
		return applyDedupRows(ds, spec)
	case domain.OpSortRows:
		return applySortRows(ds, spec)
	case domain.OpSliceRows:
		return applySliceRows(ds, spec)
	}

	return applyCells(ds, spec)
}

func applyCells(ds *domain.Dataset, spec domain.TransformSpec) (*domain.Dataset, error) {
	targets := effectiveColumns(spec)
	if len(targets) == 0 {
		return nil, fmt.Errorf("transform: column is required")
	}
	for _, col := range targets {
		if !hasColumn(ds.Columns, col) {
			return nil, fmt.Errorf("transform: column %q not found", col)
		}
	}

	// OutputColumn only applies when there is exactly one target.
	output := ""
	if len(targets) == 1 {
		output = spec.OutputColumn
	}

	rows := copyRows(ds.Rows)
	for i, row := range rows {
		for _, targetCol := range targets {
			result, err := transform.Cell(spec.Op, row[targetCol], spec.Params)
			if err != nil {
				return nil, fmt.Errorf("transform: row %d, column %q: %w", i, targetCol, err)
			}
			dest := targetCol
			if output != "" {
				dest = output
			}
			row[dest] = result
		}
	}
	return datasetFromRows(ds, rows, buildColumns(rows, ds.Columns, output)), nil
}

// effectiveColumns returns the list of columns to transform from a spec.
// spec.Columns takes precedence over spec.Column.
func effectiveColumns(spec domain.TransformSpec) []string {
	if len(spec.Columns) > 0 {
		return spec.Columns
	}
	if strings.TrimSpace(spec.Column) != "" {
		return []string{spec.Column}
	}
	return nil
}

func hasColumn(columns []domain.Column, name string) bool {
	for _, c := range columns {
		if c.Name == name {
			return true
		}
	}
	return false
}

func copyRows(rows []domain.Row) []domain.Row {
	out := make([]domain.Row, len(rows))
	for i, row := range rows {
		out[i] = cloneRow(row)
	}
	return out
}

func cloneRow(row domain.Row) domain.Row {
	clone := make(domain.Row, len(row))
	maps.Copy(clone, row)
	return clone
}

func buildColumns(rows []domain.Row, existing []domain.Column, outputCol string) []domain.Column {
	names := make([]string, 0, len(existing)+1)
	seen := make(map[string]struct{}, len(existing)+1)
	for _, col := range existing {
		names = append(names, col.Name)
		seen[col.Name] = struct{}{}
	}
	if outputCol != "" {
		if _, ok := seen[outputCol]; !ok {
			names = append(names, outputCol)
			seen[outputCol] = struct{}{}
		}
	}
	var extras []string
	for _, row := range rows {
		for name := range row {
			if _, ok := seen[name]; !ok {
				extras = append(extras, name)
				seen[name] = struct{}{}
			}
		}
	}
	sort.Strings(extras)
	names = append(names, extras...)

	columns := make([]domain.Column, 0, len(names))
	for _, name := range names {
		columns = append(columns, describeColumn(name, rows))
	}
	return columns
}

func describeColumn(name string, rows []domain.Row) domain.Column {
	col := domain.Column{Name: name}
	unique := make(map[string]struct{})
	samples := make([]string, 0, 5)
	values := make([]string, 0, len(rows))
	for _, row := range rows {
		v := row[name]
		if v == nil || fmt.Sprint(v) == "" {
			col.NullCount++
			continue
		}
		s := fmt.Sprint(v)
		values = append(values, s)
		unique[s] = struct{}{}
		if len(samples) < 5 {
			samples = appendIfMissing(samples, s)
		}
	}
	col.UniqueCount = int64(len(unique))
	col.SampleValues = samples
	col.Type = inferColumnType(values)
	return col
}

func inferColumnType(values []string) domain.ColumnType {
	if len(values) == 0 {
		return domain.ColumnTypeUnknown
	}
	ints, floats, bools, dates, jsons := 0, 0, 0, 0, 0
	for _, v := range values {
		trimmed := strings.TrimSpace(v)
		if _, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
			ints++
			floats++
			continue
		}
		if _, err := strconv.ParseFloat(trimmed, 64); err == nil {
			floats++
			continue
		}
		switch strings.ToLower(trimmed) {
		case "true", "false":
			bools++
			continue
		}
		if parsed, _ := transform.Cell(domain.OpParseDate, trimmed, nil); parsed != nil {
			dates++
			continue
		}
		var js any
		if json.Unmarshal([]byte(trimmed), &js) == nil {
			jsons++
		}
	}
	threshold := int(float64(len(values)) * 0.9)
	if threshold == 0 {
		threshold = 1
	}
	switch {
	case bools >= threshold:
		return domain.ColumnTypeBoolean
	case ints == len(values):
		return domain.ColumnTypeInteger
	case floats >= threshold:
		return domain.ColumnTypeFloat
	case dates >= threshold:
		return domain.ColumnTypeDate
	case jsons >= threshold:
		return domain.ColumnTypeJSON
	default:
		return domain.ColumnTypeString
	}
}

func appendIfMissing(slice []string, s string) []string {
	if slices.Contains(slice, s) {
		return slice
	}
	return append(slice, s)
}

// shapeOp reports operations that change the set of columns or summarise
// rows; they run only in DuckDB.
func shapeOp(op domain.TransformOp) bool {
	switch op {
	case domain.OpSelectColumns, domain.OpRenameColumns, domain.OpCast, domain.OpAggregate, domain.OpAssert:
		return true
	}
	return false
}

func applyDedupRows(ds *domain.Dataset, spec domain.TransformSpec) (*domain.Dataset, error) {
	keepLast := false
	if keep, _ := spec.Params["keep"].(string); keep == "last" {
		keepLast = true
	}
	var keyColumns []string
	if cols, ok := spec.Params["columns"].([]any); ok {
		for _, c := range cols {
			if s, _ := c.(string); s != "" {
				keyColumns = append(keyColumns, s)
			}
		}
	}
	if len(keyColumns) == 0 {
		for _, col := range ds.Columns {
			keyColumns = append(keyColumns, col.Name)
		}
	}
	for _, column := range keyColumns {
		if !hasColumn(ds.Columns, column) {
			return nil, fmt.Errorf("dedup_rows: column %q not found", column)
		}
	}
	seen := make(map[string]int) // key → index in result
	result := make([]domain.Row, 0, len(ds.Rows))
	for _, row := range ds.Rows {
		key, err := dedupRowKey(row, keyColumns)
		if err != nil {
			return nil, fmt.Errorf("dedup_rows: invalid row key: %w", err)
		}
		if idx, exists := seen[key]; exists {
			if keepLast {
				result[idx] = cloneRow(row)
			}
			continue
		}
		seen[key] = len(result)
		result = append(result, cloneRow(row))
	}
	return datasetFromRows(ds, result, ds.Columns), nil
}

// applySortRows sorts rows by a column value.
// Params:
//   - column (string): column to sort by
//   - direction (string): "asc" (default) or "desc"
func applySortRows(ds *domain.Dataset, spec domain.TransformSpec) (*domain.Dataset, error) {
	column, _ := spec.Params["column"].(string)
	direction, _ := spec.Params["direction"].(string)
	if direction == "" {
		direction = "asc"
	}
	if strings.TrimSpace(column) == "" {
		return copyDataset(ds), nil
	}
	if !hasColumn(ds.Columns, column) {
		return nil, fmt.Errorf("sort_rows: column %q not found", column)
	}
	rows := copyRows(ds.Rows)
	sort.SliceStable(rows, func(i, j int) bool {
		cmp := CompareSortValues(rows[i][column], rows[j][column])
		if direction == "desc" {
			return cmp > 0
		}
		return cmp < 0
	})
	return datasetFromRows(ds, rows, ds.Columns), nil
}

// applySliceRows keeps a contiguous range of rows.
// Params:
//   - start (int): 0-based start index (default 0)
//   - end (int): exclusive end index; -1 means EOF (default -1)
//   - count (int): alternative to end — keep this many rows from start
func applySliceRows(ds *domain.Dataset, spec domain.TransformSpec) (*domain.Dataset, error) {
	start := intParam(spec.Params, "start", 0)
	count := intParam(spec.Params, "count", -1)
	end := intParam(spec.Params, "end", -1)
	if count > 0 {
		end = start + count
	}
	total := len(ds.Rows)
	if start < 0 {
		start = 0
	}
	if start > total {
		start = total
	}
	if end < 0 || end > total {
		end = total
	}
	if end < start {
		end = start
	}
	return datasetFromRows(ds, copyRows(ds.Rows[start:end]), ds.Columns), nil
}

// copyDataset implements a no-op transform, preserving the source row count.
func copyDataset(ds *domain.Dataset) *domain.Dataset {
	out := datasetFromRows(ds, copyRows(ds.Rows), ds.Columns)
	out.RowCount = ds.RowCount
	return out
}

func datasetFromRows(ds *domain.Dataset, rows []domain.Row, columns []domain.Column) *domain.Dataset {
	return &domain.Dataset{
		ID:        uuid.NewString(),
		Name:      ds.Name,
		Columns:   columns,
		Rows:      rows,
		RowCount:  int64(len(rows)),
		CreatedAt: time.Now(),
		SourceID:  ds.ID,
	}
}

// CompareSortValues is a total order: nulls, then numbers by value, then text
// bytewise. Returns -1, 0, or 1; equal values keep their original order in a
// stable sort. (The previous comparator mixed numeric and text comparison per
// pair, which is not transitive for mixed columns.)
func CompareSortValues(a, b any) int {
	ac, an, as := transform.SortKey(a)
	bc, bn, bs := transform.SortKey(b)
	if ac != bc {
		return cmp.Compare(ac, bc)
	}
	if c := cmp.Compare(an, bn); c != 0 {
		return c
	}
	return cmp.Compare(as, bs)
}

// dedupRowKey uses a structured key so delimiter-containing values and literal
// "<nil>" strings cannot collide with other tuples or missing values.
func dedupRowKey(row domain.Row, columns []string) (string, error) {
	values := make([]any, len(columns))
	for i, column := range columns {
		values[i] = row[column]
	}
	encoded, err := json.Marshal(values)
	return string(encoded), err
}

func intParam(params map[string]any, key string, fallback int) int {
	switch v := params[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	case string:
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return fallback
}
