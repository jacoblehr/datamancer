package duckdb

import (
	"fmt"
	"strings"

	"datamancer/src/backend/domain"
)

// filterSQL keeps (or removes) rows for which the SQL condition is true. An
// empty (NULL) result counts as not true: keep drops those rows and remove
// keeps them.
func filterSQL(source string, spec domain.TransformSpec) (string, error) {
	expression, remove, err := parseFilter(spec)
	if err != nil || expression == "" {
		return "SELECT * FROM " + source, err
	}
	condition := "((" + expression + ") IS TRUE)"
	if remove {
		condition = "NOT " + condition
	}
	return "SELECT * FROM " + source + " WHERE " + condition, nil
}

// parseFilter reads filter_rows' params.expression ("" keeps every row) and
// params.mode, keep (the default) or remove.
func parseFilter(spec domain.TransformSpec) (expression string, remove bool, err error) {
	expression, _ = spec.Params["expression"].(string)
	switch mode, _ := spec.Params["mode"].(string); mode {
	case "", "keep":
	case "remove":
		remove = true
	default:
		return "", false, fmt.Errorf("filter_rows: mode must be keep or remove (got %q)", mode)
	}
	if strings.TrimSpace(expression) == "" {
		return "", remove, nil
	}
	if _, err := CheckSQLExpression(expression); err != nil {
		return "", false, fmt.Errorf("filter_rows: %w", err)
	}
	return expression, remove, nil
}

// derivedSQL writes the SQL expression's value to OutputColumn, replacing an
// existing column in place or appending a new one. DuckDB types the result.
func derivedSQL(source string, columns []domain.Column, spec domain.TransformSpec) (string, error) {
	expression, err := parseDerived(spec)
	if err != nil {
		return "", err
	}
	output := spec.OutputColumn
	if err := checkOutputName(columns, output); err != nil {
		return "", err
	}
	value := "(" + expression + ")"
	selected := []string{}
	replaced := false
	for _, column := range columns {
		if column.Name == output {
			selected = append(selected, value+" AS "+quoteIdent(output))
			replaced = true
		} else {
			selected = append(selected, quoteIdent(column.Name))
		}
	}
	if !replaced {
		selected = append(selected, value+" AS "+quoteIdent(output))
	}
	return "SELECT " + strings.Join(selected, ", ") + " FROM " + source, nil
}

// parseDerived reads a derived step's params.expression and requires its
// outputColumn.
func parseDerived(spec domain.TransformSpec) (string, error) {
	expression, _ := spec.Params["expression"].(string)
	if strings.TrimSpace(expression) == "" {
		return "", fmt.Errorf("transform: derived expression is required")
	}
	if strings.TrimSpace(spec.OutputColumn) == "" {
		return "", fmt.Errorf("transform: outputColumn is required for derived transforms")
	}
	if _, err := CheckSQLExpression(expression); err != nil {
		return "", fmt.Errorf("transform: %w", err)
	}
	return expression, nil
}
