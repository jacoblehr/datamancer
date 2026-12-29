package duckdb

import (
	"strings"

	"datamancer/src/backend/domain"
)

// DedupKeys reads dedup_rows' params.columns: the key columns, or none when
// whole rows are compared. Only a list names keys; any other shape, a single
// name included, compares whole rows.
func DedupKeys(spec domain.TransformSpec) []string {
	var keys []string
	if configured, ok := spec.Params["columns"].([]any); ok {
		for _, value := range configured {
			if name, ok := value.(string); ok && name != "" {
				keys = append(keys, name)
			}
		}
	}
	return keys
}

// ParamColumns returns the columns a step's params make it read, through the
// same parsers its SQL compiler uses. known is false when the step may read
// other columns too, or is not one whose params name columns.
func ParamColumns(spec domain.TransformSpec) (names []string, known bool) {
	switch spec.Op {
	case domain.OpSortRows:
		column, _ := spec.Params["column"].(string)
		return []string{column}, true
	case domain.OpDedupRows:
		keys := DedupKeys(spec)
		return keys, len(keys) > 0
	case domain.OpFilterRows:
		expression, _, err := parseFilter(spec)
		return expressionColumns(expression, err)
	case domain.OpDerived:
		expression, err := parseDerived(spec)
		return expressionColumns(expression, err)
	case domain.OpSelectColumns:
		listed, err := parseSelect(spec)
		return listed, err == nil
	case domain.OpRenameColumns:
		renamed, err := parseRename(spec)
		return sortedKeys(renamed), err == nil
	case domain.OpAssert:
		check, err := parseAssert(spec)
		return append(check.columns, check.column), err == nil
	case domain.OpAggregate:
		aggregate, err := parseAggregate(spec)
		names = append(aggregate.groupBy, aggregate.pivotBy)
		for _, item := range aggregate.aggregations {
			names = append(names, item.column)
		}
		return names, err == nil
	}
	return nil, false
}

func expressionColumns(expression string, err error) ([]string, bool) {
	if err != nil {
		return nil, false
	}
	if strings.TrimSpace(expression) == "" {
		return nil, true
	}
	columns, err := CheckSQLExpression(expression)
	return columns, err == nil
}
