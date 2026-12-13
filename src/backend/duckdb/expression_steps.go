package duckdb

import (
	"fmt"
	"strings"

	"refinery/src/backend/domain"
)

// Expressions in derived and filter_rows steps are SQL (see sqlexpr.go).
//
// The original "classic" expression language was removed. A step must say
// lang: sql, and an omitted language is an error rather than being read as
// SQL: classic expressions that happen to be valid SQL (lower(trim(x))) mean
// something different in SQL (an empty value stays NULL), and a recipe must
// never change its results silently.

// ClassicRemovedMessage tells an author how to fix a step written for the
// removed language. The recipe validator shows the same text.
const ClassicRemovedMessage = "this step has no lang: sql. The classic expression language was removed: add lang: sql and rewrite the expression in SQL " +
	`(text in single quotes, = for equality: status == "paid" becomes status = 'paid'; see "refinery-backend steps" for the functions)`

// requireSQLExpression checks that a step opted into SQL, and returns an
// error explaining the removal otherwise.
func requireSQLExpression(spec domain.TransformSpec) error {
	raw, present := spec.Params["lang"]
	if !present || raw == nil || raw == "" {
		return fmt.Errorf("%s", ClassicRemovedMessage)
	}
	if lang, _ := raw.(string); lang != "sql" {
		return fmt.Errorf("expression language %v is not supported: use lang: sql", raw)
	}
	return nil
}

// filterSQL keeps (or removes) rows for which the SQL condition is true. An
// empty (NULL) result counts as not true: keep drops those rows and remove
// keeps them.
func filterSQL(source string, spec domain.TransformSpec) (string, error) {
	expression, _ := spec.Params["expression"].(string)
	mode, _ := spec.Params["mode"].(string)
	if mode == "" {
		mode = "keep"
	}
	if strings.TrimSpace(expression) == "" {
		return "SELECT * FROM " + source, nil
	}
	if err := requireSQLExpression(spec); err != nil {
		return "", fmt.Errorf("filter_rows: %w", err)
	}
	if _, err := CheckSQLExpression(expression); err != nil {
		return "", fmt.Errorf("filter_rows: %w", err)
	}
	condition := "((" + expression + ") IS TRUE)"
	switch mode {
	case "keep":
	case "remove":
		condition = "NOT " + condition
	default:
		return "", fmt.Errorf("filter_rows: mode must be keep or remove (got %q)", mode)
	}
	return "SELECT * FROM " + source + " WHERE " + condition, nil
}

// derivedSQL writes the SQL expression's value to OutputColumn, replacing an
// existing column in place or appending a new one. DuckDB types the result.
func derivedSQL(source string, columns []domain.Column, spec domain.TransformSpec) (string, error) {
	expression, _ := spec.Params["expression"].(string)
	output := spec.OutputColumn
	if strings.TrimSpace(expression) == "" {
		return "", fmt.Errorf("transform: derived expression is required")
	}
	if strings.TrimSpace(output) == "" {
		return "", fmt.Errorf("transform: outputColumn is required for derived transforms")
	}
	if err := checkOutputName(columns, output); err != nil {
		return "", err
	}
	if err := requireSQLExpression(spec); err != nil {
		return "", fmt.Errorf("transform: %w", err)
	}
	if _, err := CheckSQLExpression(expression); err != nil {
		return "", fmt.Errorf("transform: %w", err)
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
