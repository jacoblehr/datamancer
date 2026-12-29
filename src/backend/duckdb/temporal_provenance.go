package duckdb

import (
	"regexp"
	"strings"

	"datamancer/src/backend/domain"
)

// TransformTimestampKinds describes only outputs whose semantics follow from
// the operation. An arbitrary expression cannot inherit a label by name.
func TransformTimestampKinds(input, right *domain.Dataset, spec domain.TransformSpec) map[string]string {
	kinds := make(map[string]string)
	copyKind := func(ds *domain.Dataset, from, to string) {
		if kind := ds.TimestampKind(from); kind != "" {
			kinds[to] = kind
		}
	}
	if spec.Op == domain.OpSQL || spec.Op == domain.OpCompare {
		return kinds
	}
	if spec.Op == domain.OpAggregate {
		agg, _ := parseAggregate(spec) // The SQL projection has already validated the spec.
		for _, column := range agg.groupBy {
			copyKind(input, column, column)
		}
		if agg.pivotBy != "" {
			return kinds // Pivot columns are named from data, so they stay unknown.
		}
		for _, a := range agg.aggregations {
			if a.fn == "min" || a.fn == "max" {
				copyKind(input, a.column, a.as)
			}
		}
		return kinds
	}
	renames := map[string]string{}
	if spec.Op == domain.OpRenameColumns {
		renames, _ = parseRename(spec)
	}
	for _, column := range input.Columns {
		name := column.Name
		if renamed := renames[name]; renamed != "" {
			name = renamed
		}
		copyKind(input, column.Name, name)
	}
	switch spec.Op {
	case domain.OpJoin:
		keys := map[string]bool{}
		for _, key := range JoinKeys(spec) {
			keys[key] = true
		}
		for _, c := range joinRightColumns(input.Columns, right.Columns, keys) {
			copyKind(right, c.input, c.output)
		}
	case domain.OpUnion:
		leftNames := make(map[string]domain.Column, len(input.Columns))
		for _, c := range input.Columns {
			leftNames[strings.ToLower(c.Name)] = c
		}
		for _, c := range right.Columns {
			if prior, shared := leftNames[strings.ToLower(c.Name)]; shared {
				// Don't classify a column whose values might have been coerced.
				if kinds[prior.Name] != right.TimestampKind(c.Name) || prior.DBType != c.DBType {
					delete(kinds, prior.Name)
				}
			} else {
				copyKind(right, c.Name, c.Name)
			}
		}
	case domain.OpDerived:
		delete(kinds, spec.OutputColumn)
		expression, _ := spec.Params["expression"].(string)
		if name := timestampReference(input.Columns, expression); name != "" {
			copyKind(input, name, spec.OutputColumn)
		}
	case domain.OpSelectColumns, domain.OpRenameColumns, domain.OpFilterRows, domain.OpSortRows, domain.OpSliceRows, domain.OpDedupRows, domain.OpAssert:
		// These operations do not rewrite values. Snapshot publication prunes dropped fields.
	default:
		if spec.OutputColumn != "" && len(spec.Columns) <= 1 {
			delete(kinds, spec.OutputColumn)
		} else if len(spec.Columns) > 0 {
			for _, name := range spec.Columns {
				delete(kinds, name)
			}
		} else {
			delete(kinds, spec.Column)
		}
	}
	return kinds
}

var bareTimestampIdentifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z_0-9]*$`)

// timestampReference recognizes just an identifier, not expressions that
// happen to have the same output type or name as an input column.
func timestampReference(columns []domain.Column, expression string) string {
	expression = strings.TrimSpace(expression)
	bare := bareTimestampIdentifier.MatchString(expression)
	for _, c := range columns {
		if (bare && strings.EqualFold(expression, c.Name)) || strings.EqualFold(expression, quoteIdent(c.Name)) {
			return c.Name
		}
	}
	return ""
}
