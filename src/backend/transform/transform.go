// Package transform applies column and row transformations to Datasets.
package transform

import (
	"encoding/json"
	"fmt"
	"net/url"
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
func Apply(ds *domain.Dataset, spec domain.TransformSpec) (*domain.Dataset, error) {
	if err := validateSpec(ds, spec); err != nil {
		return nil, err
	}

	newRows := copyRows(ds.Rows)

	targetCol := spec.Column
	outputCol := spec.OutputColumn
	if outputCol == "" {
		outputCol = targetCol
	}

	for i, row := range newRows {
		raw := row[targetCol]
		str, _ := toString(raw)

		var result interface{}
		var err error

		result, err = applyOp(spec.Op, str, spec.Params, row)
		if err != nil {
			return nil, fmt.Errorf("transform: row %d, column %q: %w", i, targetCol, err)
		}

		newRows[i][outputCol] = result
	}

	return &domain.Dataset{
		ID:        uuid.New().String(),
		Name:      ds.Name,
		Columns:   buildColumns(newRows, ds.Columns, outputCol, targetCol),
		Rows:      newRows,
		RowCount:  int64(len(newRows)),
		CreatedAt: time.Now(),
		SourceID:  ds.ID,
	}, nil
}

func validateSpec(ds *domain.Dataset, spec domain.TransformSpec) error {
	if spec.Op == "" {
		return fmt.Errorf("transform: op is required")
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
	if strings.TrimSpace(spec.Column) == "" {
		return fmt.Errorf("transform: column is required")
	}
	if !hasColumn(ds.Columns, spec.Column) {
		return fmt.Errorf("transform: column %q not found", spec.Column)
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
		if value == "" {
			return nil, nil
		}
		u, err := url.ParseRequestURI(value)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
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
	formats := []string{
		"2006-01-02",
		"01/02/2006",
		"02-01-2006",
		"January 2, 2006",
		"Jan 2, 2006",
		"2006/01/02",
	}
	if fmt2, ok := params["format"].(string); ok {
		formats = append([]string{fmt2}, formats...)
	}
	for _, f := range formats {
		if t, err := time.Parse(f, strings.TrimSpace(value)); err == nil {
			return t.Format("2006-01-02"), nil
		}
	}
	return nil, nil
}

func parseNumber(value string) interface{} {
	value = strings.TrimSpace(value)
	value = strings.ReplaceAll(value, ",", "")
	if value == "" {
		return nil
	}
	if f, err := strconv.ParseFloat(value, 64); err == nil {
		return f
	}
	return nil
}

func parseCurrency(value string) interface{} {
	// Strip common currency symbols and separators
	stripped := strings.Map(func(r rune) rune {
		if r == '$' || r == '€' || r == '£' || r == '¥' || r == ',' {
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

func buildColumns(rows []domain.Row, existing []domain.Column, outputCol, targetCol string) []domain.Column {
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
