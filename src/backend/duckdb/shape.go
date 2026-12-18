package duckdb

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"datamancer/src/backend/domain"
)

// Shape operations change the set of columns (select, rename, cast) or
// summarise rows (aggregate). They exist only as SQL.

// stringList reads a string slice parameter given as []any or []string.
func stringList(value any) []string {
	var out []string
	switch v := value.(type) {
	case []string:
		out = append(out, v...)
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
	case string:
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

// parseSelect reads select_columns' params.columns: at least one, each once.
func parseSelect(spec domain.TransformSpec) ([]string, error) {
	listed := stringList(spec.Params["columns"])
	if len(listed) == 0 {
		return nil, fmt.Errorf("select_columns: list at least one column")
	}
	seen := map[string]bool{}
	for _, name := range listed {
		if seen[name] {
			return nil, fmt.Errorf("select_columns: column %q is listed twice", name)
		}
		seen[name] = true
	}
	return listed, nil
}

// selectColumnsSQL keeps the listed columns in the listed order (mode
// "keep", the default) or drops them (mode "drop").
func selectColumnsSQL(source string, columns []domain.Column, byName map[string]domain.Column, spec domain.TransformSpec) (string, error) {
	listed, err := parseSelect(spec)
	if err != nil {
		return "", err
	}
	seen := map[string]bool{}
	for _, name := range listed {
		if _, ok := byName[name]; !ok {
			return "", fmt.Errorf("select_columns: column %q not found", name)
		}
		seen[name] = true
	}
	var kept []string
	if spec.Params["mode"] == "drop" {
		for _, column := range columns {
			if !seen[column.Name] {
				kept = append(kept, quoteIdent(column.Name))
			}
		}
		userKept := 0
		for _, column := range columns {
			if column.Name != SourceOrdinalColumn && !seen[column.Name] {
				userKept++
			}
		}
		if userKept == 0 {
			return "", fmt.Errorf("select_columns: dropping every column leaves nothing")
		}
	} else {
		for _, name := range listed {
			kept = append(kept, quoteIdent(name))
		}
		// Keep lineage metadata with a single-input projection, without making
		// the reserved column selectable or part of user-visible semantics.
		for _, column := range columns {
			if column.Name == SourceOrdinalColumn {
				kept = append(kept, quoteIdent(column.Name))
				break
			}
		}
	}
	if len(kept) == 0 || (len(kept) == 1 && kept[0] == quoteIdent(SourceOrdinalColumn)) {
		return "", fmt.Errorf("select_columns: selection leaves no user columns")
	}
	return "SELECT " + strings.Join(kept, ", ") + " FROM " + source, nil
}

// parseRename reads rename_columns' params.mapping {old: new}; every new
// name is non-empty text.
func parseRename(spec domain.TransformSpec) (map[string]string, error) {
	mapping, _ := spec.Params["mapping"].(map[string]any)
	if len(mapping) == 0 {
		return nil, fmt.Errorf("rename_columns: give at least one old → new name")
	}
	renamed := make(map[string]string, len(mapping))
	for _, old := range slices.Sorted(maps.Keys(mapping)) {
		name, _ := mapping[old].(string)
		if name = strings.TrimSpace(name); name == "" {
			return nil, fmt.Errorf("rename_columns: new name for %q is empty", old)
		}
		renamed[old] = name
	}
	return renamed, nil
}

// renameColumnsSQL renames columns with params.mapping {old: new}, keeping
// column order. The resulting names must be unique and non-empty.
func renameColumnsSQL(source string, columns []domain.Column, byName map[string]domain.Column, spec domain.TransformSpec) (string, error) {
	renamed, err := parseRename(spec)
	if err != nil {
		return "", err
	}
	for old := range renamed {
		if _, ok := byName[old]; !ok {
			return "", fmt.Errorf("rename_columns: column %q not found", old)
		}
	}
	final := map[string]string{}
	selected := make([]string, 0, len(columns))
	for _, column := range columns {
		name := column.Name
		if next, ok := renamed[name]; ok {
			name = next
		}
		if prior, clash := final[strings.ToLower(name)]; clash {
			return "", fmt.Errorf("rename_columns: %q would be both %q and %q", name, prior, column.Name)
		}
		final[strings.ToLower(name)] = column.Name
		selected = append(selected, quoteIdent(column.Name)+" AS "+quoteIdent(name))
	}
	return "SELECT " + strings.Join(selected, ", ") + " FROM " + source, nil
}

var castTypes = map[string]string{
	"string":  "VARCHAR",
	"integer": "BIGINT",
	"float":   "DOUBLE",
	"boolean": "BOOLEAN",
	"date":    "DATE",
}

// castSQLType reads a cast step's params.type, one of domain.CastTypes.
func castSQLType(spec domain.TransformSpec) (string, error) {
	target, _ := spec.Params["type"].(string)
	sqlType, ok := castTypes[target]
	if !ok {
		return "", fmt.Errorf("cast: type must be one of %s (got %q)", strings.Join(domain.CastTypes, ", "), target)
	}
	return sqlType, nil
}

// castExpression converts a column with TRY_CAST: values that cannot be
// converted become null (and are reported as emptied by run metrics).
// Text is trimmed first so " 42 " becomes 42.
func castExpression(name string, column domain.Column, spec domain.TransformSpec) (string, error) {
	sqlType, err := castSQLType(spec)
	if err != nil {
		return "", err
	}
	value := quoteIdent(name)
	if column.Type == domain.ColumnTypeString && sqlType != "VARCHAR" {
		value = "trim(" + value + ")"
	}
	if sqlType == "BIGINT" {
		// "3.0" is a valid integer; "3.5" is not.
		return fmt.Sprintf("CASE WHEN TRY_CAST(%s AS DOUBLE) = floor(TRY_CAST(%s AS DOUBLE)) THEN TRY_CAST(TRY_CAST(%s AS DOUBLE) AS BIGINT) END", value, value, value), nil
	}
	return fmt.Sprintf("TRY_CAST(%s AS %s)", value, sqlType), nil
}

var aggregateFunctions = map[string]string{
	"count":          "count(%s)",
	"count_distinct": "count(DISTINCT %s)",
	"sum":            "sum(%s)",
	"avg":            "avg(%s)",
	"min":            "min(%s)",
	"max":            "max(%s)",
}

// aggregation is one validated item of params.aggregations.
type aggregation struct {
	fn, column, as string
	equals         string // the pivot category, with pivotBy
}

// aggregateSpec is a validated aggregate step.
type aggregateSpec struct {
	groupBy      []string
	pivotBy      string
	aggregations []aggregation
}

// parseAggregate reads params.groupBy, params.pivotBy and
// params.aggregations [{column, fn, as, equals}]. Output names default to fn
// or fn_column and must be unique (case-insensitively) with the group columns.
func parseAggregate(spec domain.TransformSpec) (aggregateSpec, error) {
	a := aggregateSpec{groupBy: stringList(spec.Params["groupBy"])}
	a.pivotBy, _ = spec.Params["pivotBy"].(string)
	items, _ := spec.Params["aggregations"].([]any)
	if len(items) == 0 {
		return a, fmt.Errorf("aggregate: add at least one aggregation")
	}
	names := map[string]bool{}
	claim := func(name string) error {
		if names[strings.ToLower(name)] {
			return fmt.Errorf("aggregate: output column %q appears twice", name)
		}
		names[strings.ToLower(name)] = true
		return nil
	}
	for _, name := range a.groupBy {
		if err := claim(name); err != nil {
			return a, err
		}
	}
	for i, item := range items {
		raw, _ := item.(map[string]any)
		agg := aggregation{}
		agg.fn, _ = raw["fn"].(string)
		agg.column, _ = raw["column"].(string)
		agg.as, _ = raw["as"].(string)
		if _, ok := aggregateFunctions[agg.fn]; !ok {
			return a, fmt.Errorf("aggregate %d: function must be one of %s", i+1, strings.Join(sortedKeys(aggregateFunctions), ", "))
		}
		if agg.column == "" && agg.fn != "count" {
			return a, fmt.Errorf("aggregate %d: %s needs a column", i+1, agg.fn)
		}
		if strings.TrimSpace(agg.as) == "" {
			if a.pivotBy != "" {
				return a, fmt.Errorf("aggregate %d: name the pivot output column", i+1)
			}
			agg.as = agg.fn
			if agg.column != "" {
				agg.as = agg.fn + "_" + agg.column
			}
		}
		if err := claim(agg.as); err != nil {
			return a, err
		}
		if a.pivotBy != "" {
			var ok bool
			if agg.equals, ok = raw["equals"].(string); !ok {
				return a, fmt.Errorf("aggregate %d: choose a pivot value (equals)", i+1)
			}
		}
		a.aggregations = append(a.aggregations, agg)
	}
	return a, nil
}

// aggregateSQL groups rows by params.groupBy and computes
// params.aggregations. count without a column counts rows. With pivotBy, each
// aggregation's equals selects an explicit category, keeping the output
// schema stable even when a category is absent.
func aggregateSQL(source string, byName map[string]domain.Column, spec domain.TransformSpec) (string, error) {
	a, err := parseAggregate(spec)
	if err != nil {
		return "", err
	}
	if a.pivotBy != "" {
		if _, ok := byName[a.pivotBy]; !ok {
			return "", fmt.Errorf("aggregate: pivot column %q not found", a.pivotBy)
		}
	}
	var selected, keys []string
	for _, name := range a.groupBy {
		if _, ok := byName[name]; !ok {
			return "", fmt.Errorf("aggregate: group column %q not found", name)
		}
		keys = append(keys, quoteIdent(name))
		selected = append(selected, quoteIdent(name))
	}
	for i, agg := range a.aggregations {
		argument := "*"
		if agg.column != "" {
			if _, ok := byName[agg.column]; !ok {
				return "", fmt.Errorf("aggregate %d: column %q not found", i+1, agg.column)
			}
			argument = quoteIdent(agg.column)
		}
		expr := fmt.Sprintf(aggregateFunctions[agg.fn], argument)
		if a.pivotBy != "" {
			expr += " FILTER (WHERE CAST(" + quoteIdent(a.pivotBy) + " AS VARCHAR) = " + quoteLiteral(agg.equals) + ")"
		}
		selected = append(selected, expr+" AS "+quoteIdent(agg.as))
	}
	query := "SELECT " + strings.Join(selected, ", ") + " FROM " + source
	if len(keys) > 0 {
		order := strings.Join(keys, " NULLS LAST, ") + " NULLS LAST"
		query += " GROUP BY " + strings.Join(keys, ", ") + " ORDER BY " + order
	}
	return query, nil
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
