package transform
// Package transform applies column and row transformations to Datasets.
package transform

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	"refinery/src/backend/domain"

	"github.com/google/uuid"
)

// DiffResult summarises the changes made by applying a transform.
type DiffResult struct {
	Before      *domain.Dataset  `json:"before"`
	After       *domain.Dataset  `json:"after"`
	Summary     domain.DiffSummary `json:"summary"`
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
	newRows := copyRows(ds.Rows)
	changed := int64(0)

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

		result, err = applyOp(spec.Op, str, spec.Params)
		if err != nil {
			return nil, fmt.Errorf("transform: row %d, column %q: %w", i, targetCol, err)
		}

		if fmt.Sprint(result) != fmt.Sprint(raw) {
			changed++
		}
		newRows[i][outputCol] = result
	}

	// Build new columns list
	newCols := buildColumns(newRows, ds.Columns, outputCol, targetCol)

	return &domain.Dataset{
		ID:        uuid.New().String(),
		Name:      ds.Name,
		Columns:   newCols,
		Rows:      newRows,
		RowCount:  int64(len(newRows)),
		CreatedAt: time.Now(),
		SourceID:  ds.ID,
	}, nil
}

func applyOp(op domain.TransformOp, value string, params map[string]interface{}) (interface{}, error) {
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
		idx := 0
		if i, ok := params["index"].(float64); ok {
			idx = int(i)
		}
		parts := strings.Split(value, sep)
		if idx < len(parts) {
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
	var f float64
	if _, err := fmt.Sscanf(value, "%f", &f); err == nil {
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
	// If output is a new column, append it; otherwise replace the target column.
	if outputCol == targetCol {
		return existing
	}
	// New derived column — add to list.
	return append(existing, domain.Column{Name: outputCol, Type: domain.ColumnTypeUnknown})
}

func diffSummary(before, after *domain.Dataset) domain.DiffSummary {
	var changed int64
	for i := range before.Rows {
		if i >= len(after.Rows) {
			break
		}
		for k, bv := range before.Rows[i] {
			av := after.Rows[i][k]
			if fmt.Sprint(bv) != fmt.Sprint(av) {
				changed++
				break
			}
		}
	}
	return domain.DiffSummary{
		TotalRows:   before.RowCount,
		ChangedRows: changed,
	}
}
