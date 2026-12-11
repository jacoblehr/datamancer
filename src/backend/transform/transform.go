// Package transform applies column and row transformations to Datasets.
package transform

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"refinery/src/backend/domain"
	"refinery/src/backend/dsl"

	"github.com/google/uuid"
)

// DiffResult summarises the changes made by applying a transform.
type DiffResult struct {
	Before  *domain.Dataset    `json:"before"`
	After   *domain.Dataset    `json:"after"`
	Summary domain.DiffSummary `json:"summary"`
}

// Preview applies spec to a dataset (up to previewRows rows) and returns a DiffResult.
// The original dataset is NOT modified.
func Preview(ds *domain.Dataset, spec domain.TransformSpec, previewRows int) (*DiffResult, error) {
	rows := ds.Rows
	if previewRows > 0 && len(rows) > previewRows {
		rows = rows[:previewRows]
	}
	preview := &domain.Dataset{
		ID:        ds.ID,
		Name:      ds.Name,
		Columns:   ds.Columns,
		Rows:      copyRows(rows),
		RowCount:  int64(len(rows)),
		CreatedAt: ds.CreatedAt,
	}
	after, err := Apply(preview, spec)
	if err != nil {
		return nil, err
	}
	return &DiffResult{
		Before:  preview,
		After:   after,
		Summary: diffSummary(preview, after),
	}, nil
}

// Apply applies spec to ds and returns a new Dataset.
// The input dataset is never mutated.
// If spec.Columns is non-empty, the same op is applied to each column in-place
// (OutputColumn is ignored for multi-column transforms).
func Apply(ds *domain.Dataset, spec domain.TransformSpec) (*domain.Dataset, error) {
	if err := validateSpec(ds, spec); err != nil {
		return nil, err
	}

	// Row-level ops operate on the whole dataset, not per-cell.
	switch spec.Op {
	case domain.OpFilterRows:
		return applyFilterRows(ds, spec)
	case domain.OpDedupRows:
		return applyDedupRows(ds, spec)
	case domain.OpSortRows:
		return applySortRows(ds, spec)
	case domain.OpSliceRows:
		return applySliceRows(ds, spec)
	}

	newRows := copyRows(ds.Rows)

	if spec.Op == domain.OpDerived {
		// Derived: expression produces a single output column; no source column is needed.
		outputCol := spec.OutputColumn
		for i, row := range newRows {
			result, err := applyOp(spec.Op, "", spec.Params, row)
			if err != nil {
				return nil, fmt.Errorf("transform: row %d: %w", i, err)
			}
			newRows[i][outputCol] = result
		}
		return &domain.Dataset{
			ID:        uuid.New().String(),
			Name:      ds.Name,
			Columns:   buildColumns(newRows, ds.Columns, outputCol, ""),
			Rows:      newRows,
			RowCount:  int64(len(newRows)),
			CreatedAt: time.Now(),
			SourceID:  ds.ID,
		}, nil
	}

	// Multi-column (or single-column) transform.
	targets := effectiveColumns(spec)

	// OutputColumn only applies when there is exactly one target.
	buildSrc := ""
	buildDst := ""
	if len(targets) == 1 {
		buildSrc = targets[0]
		buildDst = spec.OutputColumn
		if buildDst == "" {
			buildDst = buildSrc
		}
	}

	for i, row := range newRows {
		for _, targetCol := range targets {
			result, err := Cell(spec.Op, row[targetCol], spec.Params)
			if err != nil {
				return nil, fmt.Errorf("transform: row %d, column %q: %w", i, targetCol, err)
			}
			dest := targetCol
			if len(targets) == 1 && buildDst != targetCol {
				dest = buildDst
			}
			newRows[i][dest] = result
		}
	}

	return &domain.Dataset{
		ID:        uuid.New().String(),
		Name:      ds.Name,
		Columns:   buildColumns(newRows, ds.Columns, buildDst, buildSrc),
		Rows:      newRows,
		RowCount:  int64(len(newRows)),
		CreatedAt: time.Now(),
		SourceID:  ds.ID,
	}, nil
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

// ValidateOperation rejects unknown operations even for empty datasets, where
// the per-row execution loop would otherwise never discover the error.
func ValidateOperation(op domain.TransformOp) error {
	switch op {
	case domain.OpTrim, domain.OpLowerCase, domain.OpUpperCase, domain.OpTitleCase,
		domain.OpParseDate, domain.OpParseNumber, domain.OpParseCurrency, domain.OpParseJSON, domain.OpParseBoolean,
		domain.OpExtractDomain, domain.OpExtractRegex, domain.OpSplit,
		domain.OpReplace, domain.OpMapEnum, domain.OpFill,
		domain.OpValidateEmail, domain.OpValidateURL, domain.OpValidateRegex,
		domain.OpDerived, domain.OpFilterRows, domain.OpDedupRows, domain.OpSortRows, domain.OpSliceRows:
		return nil
	case "":
		return fmt.Errorf("transform: op is required")
	default:
		return fmt.Errorf("transform: unsupported operation %q", op)
	}
}

func validateSpec(ds *domain.Dataset, spec domain.TransformSpec) error {
	if err := ValidateOperation(spec.Op); err != nil {
		return err
	}
	// Row-level ops don't require a source column.
	if isRowOp(spec.Op) {
		return nil
	}
	if spec.Op == domain.OpDerived {
		if expr, _ := spec.Params["expression"].(string); strings.TrimSpace(expr) == "" {
			return fmt.Errorf("transform: derived expression is required")
		}
		if strings.TrimSpace(spec.OutputColumn) == "" {
			return fmt.Errorf("transform: outputColumn is required for derived transforms")
		}
		return nil
	}
	targets := effectiveColumns(spec)
	if len(targets) == 0 {
		return fmt.Errorf("transform: column is required")
	}
	for _, col := range targets {
		if !hasColumn(ds.Columns, col) {
			return fmt.Errorf("transform: column %q not found", col)
		}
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

// Cell applies a single-cell operation to a raw value, exactly as Apply does
// for each targeted cell: nil becomes "", other values their fmt.Sprint text.
// The DuckDB path calls it through a scalar UDF for operations it has no
// native SQL for, so both paths share one implementation.
func Cell(op domain.TransformOp, raw interface{}, params map[string]interface{}) (interface{}, error) {
	str, _ := toString(raw)
	return applyOp(op, str, params, nil)
}

func applyOp(op domain.TransformOp, value string, params map[string]interface{}, row domain.Row) (interface{}, error) {
	switch op {
	case domain.OpTrim:
		return strings.TrimSpace(value), nil

	case domain.OpLowerCase:
		return strings.ToLower(value), nil

	case domain.OpUpperCase:
		return strings.ToUpper(value), nil

	case domain.OpTitleCase:
		return toTitleCase(value), nil

	case domain.OpReplace:
		from, _ := params["from"].(string)
		if from == "" {
			return value, nil
		}
		to, _ := params["to"].(string)
		return strings.ReplaceAll(value, from, to), nil

	case domain.OpFill:
		if value == "" {
			fill, _ := params["value"].(string)
			return fill, nil
		}
		return value, nil

	case domain.OpExtractDomain:
		if idx := strings.Index(value, "@"); idx >= 0 {
			return value[idx+1:], nil
		}
		return nil, nil

	case domain.OpExtractRegex:
		pattern, _ := params["pattern"].(string)
		if pattern == "" {
			return value, nil
		}
		re, err := regexp.Compile(pattern)
		if err != nil {
			return nil, fmt.Errorf("invalid regex: %w", err)
		}
		match := re.FindString(value)
		if match == "" {
			return nil, nil
		}
		return match, nil

	case domain.OpSplit:
		sep, _ := params["sep"].(string)
		if sep == "" {
			sep = ","
		}
		idx := intParam(params, "index", 0)
		parts := strings.Split(value, sep)
		if idx >= 0 && idx < len(parts) {
			return strings.TrimSpace(parts[idx]), nil
		}
		return nil, nil

	case domain.OpMapEnum:
		mapping, ok := params["mapping"].(map[string]interface{})
		if !ok {
			return value, nil
		}
		if mapped, ok := mapping[value]; ok {
			return fmt.Sprint(mapped), nil
		}
		return value, nil

	case domain.OpValidateEmail:
		reEmail := regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)
		if value == "" {
			return nil, nil
		}
		if reEmail.MatchString(value) {
			return value, nil
		}
		return nil, nil // mark invalid as null; consumers can filter

	case domain.OpParseBoolean:
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "true", "yes", "1", "on":
			return true, nil
		case "false", "no", "0", "off":
			return false, nil
		}
		return nil, nil

	case domain.OpParseJSON:
		if value == "" {
			return nil, nil
		}
		var parsed interface{}
		if err := json.Unmarshal([]byte(value), &parsed); err != nil {
			return nil, nil // treat un-parseable JSON as null
		}
		// If a key path is specified, extract a nested field.
		if key, ok := params["key"].(string); ok && key != "" {
			if m, ok := parsed.(map[string]interface{}); ok {
				return fmt.Sprint(m[key]), nil
			}
			return nil, nil
		}
		// Re-serialise to normalised JSON string.
		out, _ := json.Marshal(parsed)
		return string(out), nil

	case domain.OpValidateURL:
		if value == "" || !urlPattern.MatchString(value) {
			return nil, nil
		}
		return value, nil

	case domain.OpValidateRegex:
		pattern, _ := params["pattern"].(string)
		if pattern == "" || value == "" {
			return value, nil
		}
		re, err := regexp.Compile(pattern)
		if err != nil {
			return nil, fmt.Errorf("invalid pattern: %w", err)
		}
		if re.MatchString(value) {
			return value, nil
		}
		return nil, nil

	case domain.OpDerived:
		exprStr, _ := params["expression"].(string)
		if exprStr == "" {
			return value, nil
		}
		expr, err := dsl.Parse(exprStr)
		if err != nil {
			return nil, fmt.Errorf("invalid expression: %w", err)
		}
		// Convert domain.Row to map[string]interface{} for the DSL evaluator.
		rowMap := make(map[string]interface{}, len(row))
		for k, v := range row {
			rowMap[k] = v
		}
		return dsl.EvalRow(expr, rowMap)

	case domain.OpParseDate:
		return parseDate(value, params)

	case domain.OpParseNumber:
		return parseNumber(value), nil

	case domain.OpParseCurrency:
		return parseCurrency(value), nil

	default:
		return value, nil
	}
}

func parseDate(value string, params map[string]interface{}) (interface{}, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil, nil
	}

	outFmt := dateOutputFormat(params)

	// Handle Unix timestamps (integer seconds or milliseconds)
	if unix, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
		var t time.Time
		switch {
		case unix >= 1_000_000_000_000: // milliseconds (~year 2001 at ms scale)
			t = time.Unix(unix/1000, (unix%1000)*1_000_000).UTC()
		case unix >= 100_000_000: // seconds (>= ~1973)
			t = time.Unix(unix, 0).UTC()
		}
		if !t.IsZero() {
			return t.Format(outFmt), nil
		}
	}

	formats := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05 MST",
		"2006-01-02 15:04:05",
		"2006-01-02",
		"01/02/2006",
		"01/02/06",
		"1/2/2006",
		"1/2/06",
		"02-01-2006",
		"02/01/2006",
		"2/1/2006",
		"January 2, 2006",
		"Jan 2, 2006",
		"2 January 2006",
		"2 Jan 2006",
		"02 Jan 2006",
		"Jan 2 2006",
		"2006/01/02",
		"2006.01.02",
		"01-02-2006",
		time.RFC1123,
		time.RFC1123Z,
		"Jan 2006",
		"January 2006",
	}
	if fmt2, ok := params["format"].(string); ok && fmt2 != "" {
		formats = append([]string{fmt2}, formats...)
	}
	for _, f := range formats {
		if t, err := time.Parse(f, trimmed); err == nil {
			return t.Format(outFmt), nil
		}
	}
	return nil, nil
}

// dateOutputFormat returns the strftime-like layout from params["outputFormat"],
// defaulting to ISO date only ("2006-01-02").
func dateOutputFormat(params map[string]interface{}) string {
	if params != nil {
		if f, ok := params["outputFormat"].(string); ok && f != "" {
			return f
		}
	}
	return "2006-01-02"
}

// parseNumber trims the value, removes thousands separators (commas) and
// accepts only plain decimal/exponent syntax (NumberPattern). Hex, NaN, Inf,
// underscores and out-of-range values are null. duckdb.TransformSQL applies
// the same rule.
func parseNumber(value string) interface{} {
	value = strings.ReplaceAll(strings.TrimSpace(value), ",", "")
	if !numberPattern.MatchString(value) {
		return nil
	}
	f, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsInf(f, 0) {
		return nil
	}
	return f
}

// CurrencySymbols are removed, with commas, before parse_currency parses a number.
const CurrencySymbols = "$€£¥"

func parseCurrency(value string) interface{} {
	// Strip common currency symbols and separators
	stripped := strings.Map(func(r rune) rune {
		if r == ',' || strings.ContainsRune(CurrencySymbols, r) {
			return -1
		}
		return r
	}, strings.TrimSpace(value))
	return parseNumber(stripped)
}

func toTitleCase(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		runes := []rune(w)
		if len(runes) > 0 {
			runes[0] = unicode.ToUpper(runes[0])
			for j := 1; j < len(runes); j++ {
				runes[j] = unicode.ToLower(runes[j])
			}
		}
		words[i] = string(runes)
	}
	return strings.Join(words, " ")
}

func toString(v interface{}) (string, bool) {
	if v == nil {
		return "", false
	}
	return fmt.Sprint(v), true
}

func intParam(params map[string]interface{}, key string, fallback int) int {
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

func copyRows(rows []domain.Row) []domain.Row {
	out := make([]domain.Row, len(rows))
	for i, row := range rows {
		newRow := make(domain.Row, len(row))
		for k, v := range row {
			newRow[k] = v
		}
		out[i] = newRow
	}
	return out
}

func buildColumns(rows []domain.Row, existing []domain.Column, outputCol, _ string) []domain.Column {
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

func diffSummary(before, after *domain.Dataset) domain.DiffSummary {
	var changed int64
	for i := range before.Rows {
		if i >= len(after.Rows) {
			break
		}
		rowChanged := false
		for k, bv := range before.Rows[i] {
			av := after.Rows[i][k]
			if fmt.Sprint(bv) != fmt.Sprint(av) {
				changed++
				rowChanged = true
				break
			}
		}
		if !rowChanged && hasAddedValue(before.Rows[i], after.Rows[i]) {
			changed++
		}
	}
	return domain.DiffSummary{
		TotalRows:   before.RowCount,
		ChangedRows: changed,
	}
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
		if parsed, _ := parseDate(trimmed, nil); parsed != nil {
			dates++
			continue
		}
		var js interface{}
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
	for _, v := range slice {
		if v == s {
			return slice
		}
	}
	return append(slice, s)
}

func hasAddedValue(before, after domain.Row) bool {
	for k, av := range after {
		if _, ok := before[k]; !ok && av != nil && fmt.Sprint(av) != "" {
			return true
		}
	}
	return false
}

// ── Row-level operations ──────────────────────────────────────────────────────

func isRowOp(op domain.TransformOp) bool {
	switch op {
	case domain.OpFilterRows, domain.OpDedupRows, domain.OpSortRows, domain.OpSliceRows:
		return true
	}
	return false
}

// applyFilterRows keeps or removes rows where the DSL expression is truthy.
// Params:
//   - expression (string): DSL expression evaluated per row
//   - mode (string): "keep" (default) or "remove"
//
// FilterMatches reports whether a filter_rows expression is truthy for a row;
// evaluation errors count as false. The DuckDB filter UDF calls it directly.
func FilterMatches(expr dsl.Expression, row map[string]interface{}) bool {
	result, err := dsl.EvalRow(expr, row)
	return err == nil && isTruthy(result)
}

func applyFilterRows(ds *domain.Dataset, spec domain.TransformSpec) (*domain.Dataset, error) {
	exprStr, _ := spec.Params["expression"].(string)
	mode, _ := spec.Params["mode"].(string)
	if mode == "" {
		mode = "keep"
	}
	if strings.TrimSpace(exprStr) == "" {
		return copyDataset(ds), nil
	}
	expr, err := dsl.Parse(exprStr)
	if err != nil {
		return nil, fmt.Errorf("filter_rows: invalid expression: %w", err)
	}
	kept := make([]domain.Row, 0, len(ds.Rows))
	for _, row := range ds.Rows {
		rowMap := make(map[string]interface{}, len(row))
		for k, v := range row {
			rowMap[k] = v
		}
		truthy := FilterMatches(expr, rowMap)
		if (mode == "keep" && truthy) || (mode == "remove" && !truthy) {
			newRow := make(domain.Row, len(row))
			for k, v := range row {
				newRow[k] = v
			}
			kept = append(kept, newRow)
		}
	}
	return &domain.Dataset{
		ID:        uuid.New().String(),
		Name:      ds.Name,
		Columns:   ds.Columns,
		Rows:      kept,
		RowCount:  int64(len(kept)),
		CreatedAt: time.Now(),
		SourceID:  ds.ID,
	}, nil
}

// applyDedupRows removes duplicate rows, keeping the first or last occurrence.
// Params:
//   - columns ([]interface{}): column names to deduplicate on (default: all)
//   - keep (string): "first" (default) or "last"
func applyDedupRows(ds *domain.Dataset, spec domain.TransformSpec) (*domain.Dataset, error) {
	keepLast := false
	if keep, _ := spec.Params["keep"].(string); keep == "last" {
		keepLast = true
	}
	var keyColumns []string
	if cols, ok := spec.Params["columns"].([]interface{}); ok {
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
				newRow := make(domain.Row, len(row))
				for k, v := range row {
					newRow[k] = v
				}
				result[idx] = newRow
			}
			// keep first: skip duplicate
		} else {
			seen[key] = len(result)
			newRow := make(domain.Row, len(row))
			for k, v := range row {
				newRow[k] = v
			}
			result = append(result, newRow)
		}
	}
	return &domain.Dataset{
		ID:        uuid.New().String(),
		Name:      ds.Name,
		Columns:   ds.Columns,
		Rows:      result,
		RowCount:  int64(len(result)),
		CreatedAt: time.Now(),
		SourceID:  ds.ID,
	}, nil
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
	return &domain.Dataset{
		ID:        uuid.New().String(),
		Name:      ds.Name,
		Columns:   ds.Columns,
		Rows:      rows,
		RowCount:  int64(len(rows)),
		CreatedAt: time.Now(),
		SourceID:  ds.ID,
	}, nil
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
	kept := copyRows(ds.Rows[start:end])
	return &domain.Dataset{
		ID:        uuid.New().String(),
		Name:      ds.Name,
		Columns:   ds.Columns,
		Rows:      kept,
		RowCount:  int64(len(kept)),
		CreatedAt: time.Now(),
		SourceID:  ds.ID,
	}, nil
}

// copyDataset returns a new Dataset that is a shallow copy of ds.
func copyDataset(ds *domain.Dataset) *domain.Dataset {
	return &domain.Dataset{
		ID:        uuid.New().String(),
		Name:      ds.Name,
		Columns:   ds.Columns,
		Rows:      copyRows(ds.Rows),
		RowCount:  ds.RowCount,
		CreatedAt: time.Now(),
		SourceID:  ds.ID,
	}
}

// isTruthy returns whether v is a truthy value for row filtering expressions.
func isTruthy(v interface{}) bool {
	if v == nil {
		return false
	}
	switch t := v.(type) {
	case bool:
		return t
	case int:
		return t != 0
	case int64:
		return t != 0
	case float64:
		return t != 0
	case string:
		lo := strings.ToLower(strings.TrimSpace(t))
		return lo != "" && lo != "0" && lo != "false"
	}
	return true
}

// NumberPattern defines which values sort numerically. It is deliberately
// narrower than strconv.ParseFloat (no spaces, NaN, Inf, hex or underscores)
// so DuckDB's sort keys can apply exactly the same rule; see duckdb.SortSQL.
const NumberPattern = `^[+-]?([0-9]+\.?[0-9]*|\.[0-9]+)([eE][+-]?[0-9]+)?$`

var numberPattern = regexp.MustCompile(NumberPattern)

// URLPattern defines validate_url (shared with duckdb.TransformSQL): an
// http/https scheme in any case, optional user info, a host or bracketed IPv6
// address, an optional port, and an optional path/query/fragment, with no
// whitespace or control characters anywhere.
const URLPattern = `^(?i:https?)://([^\x00-\x20\x7f\p{Z}/?#@]+@)?(\[[0-9A-Fa-f:.]+\]|[^\x00-\x20\x7f\p{Z}/?#@:\[\]]+)(:[0-9]{1,5})?([/?#][^\x00-\x20\x7f\p{Z}]*)?$`

var urlPattern = regexp.MustCompile(URLPattern)

// Sort classes, in ascending order.
const (
	sortNull = iota
	sortNumber
	sortText
)

// SortKey classifies a value by its fmt.Sprint text: null, number (if the
// text matches NumberPattern; out-of-range values become ±Inf, as in DuckDB),
// or text compared bytewise.
func SortKey(v interface{}) (class int, number float64, text string) {
	if v == nil {
		return sortNull, 0, ""
	}
	text = fmt.Sprint(v)
	if numberPattern.MatchString(text) {
		number, _ = strconv.ParseFloat(text, 64) // ErrRange still yields ±Inf/0
		return sortNumber, number, ""
	}
	return sortText, 0, text
}

// CompareSortValues is a total order: nulls, then numbers by value, then text
// bytewise. Returns -1, 0, or 1; equal values keep their original order in a
// stable sort. (The previous comparator mixed numeric and text comparison per
// pair, which is not transitive for mixed columns.)
func CompareSortValues(a, b interface{}) int {
	ac, an, as := SortKey(a)
	bc, bn, bs := SortKey(b)
	switch {
	case ac != bc:
		return cmpInt(ac, bc)
	case ac == sortNumber:
		switch {
		case an < bn:
			return -1
		case an > bn:
			return 1
		}
		return 0
	default:
		return strings.Compare(as, bs)
	}
}

func cmpInt(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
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
