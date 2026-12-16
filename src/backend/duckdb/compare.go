package duckdb

import (
	"fmt"
	"strconv"
	"strings"

	"datamancer/src/backend/domain"
)

// CompareRelation compiles the duplicate-safe, typed compare relation. The
// relation deliberately keeps heterogeneous values as tagged display text;
// numeric delta and tolerance remain DECIMAL values.
func (s *Store) CompareRelation(expected, actual *domain.Dataset, spec domain.TransformSpec) (string, error) {
	keys, err := compareMappings(spec.Params["keys"], "key")
	if err != nil {
		return "", err
	}
	fields, err := compareFields(spec.Params["fields"])
	if err != nil {
		return "", err
	}
	ignored := stringSet(spec.Params["ignore"])
	keyExpected := map[string]bool{}
	for _, k := range keys {
		keyExpected[k.expected] = true
	}
	if len(fields) == 0 {
		for _, c := range expected.Columns {
			if !keyExpected[c.Name] && !ignored[c.Name] && hasColumn(actual.Columns, c.Name) {
				fields = append(fields, compareField{expected: c.Name, actual: c.Name})
			}
		}
	}
	if len(fields) == 0 {
		return "", fmt.Errorf("compare: no comparable fields remain after keys and ignore")
	}

	expectedCols, actualCols := columnMap(expected.Columns), columnMap(actual.Columns)
	for _, k := range keys {
		if _, ok := expectedCols[k.expected]; !ok {
			return "", fmt.Errorf("compare: expected key column %q not found", k.expected)
		}
		if _, ok := actualCols[k.actual]; !ok {
			return "", fmt.Errorf("compare: actual key column %q not found", k.actual)
		}
	}
	for i := range fields {
		f := &fields[i]
		if f.expectedExpression != "" {
			if _, err := CheckSQLExpression(f.expectedExpression); err != nil {
				return "", fmt.Errorf("compare: expected field %q expression: %w", f.expected, err)
			}
		}
		if f.actualExpression != "" {
			if _, err := CheckSQLExpression(f.actualExpression); err != nil {
				return "", fmt.Errorf("compare: actual field %q expression: %w", f.actual, err)
			}
		}
		if c, ok := expectedCols[f.expected]; ok {
			f.numeric = c.Type == domain.ColumnTypeInteger || c.Type == domain.ColumnTypeFloat
		}
		if _, ok := expectedCols[f.expected]; !ok && f.expectedExpression == "" {
			return "", fmt.Errorf("compare: expected field column %q not found", f.expected)
		}
		if _, ok := actualCols[f.actual]; !ok && f.actualExpression == "" {
			return "", fmt.Errorf("compare: actual field column %q not found", f.actual)
		}
	}

	ek, ak := make([]string, len(keys)), make([]string, len(keys))
	rawE, rawA := make([]string, len(keys)), make([]string, len(keys))
	for i, k := range keys {
		ek[i] = normalizeKey(quoteIdent(k.expected), k.normalization, k.cast, false)
		ak[i] = normalizeKey(quoteIdent(k.actual), k.normalization, k.cast, false)
		rawE[i], rawA[i] = quoteIdent(k.expected), quoteIdent(k.actual)
	}
	keyAlias := func(prefix string, i int) string { return prefix + "_k" + strconv.Itoa(i) }
	idE := quoteLiteral("expected:"+expected.ID) + " || ':' || CAST(row_number() OVER () AS VARCHAR)"
	idA := quoteLiteral("actual:"+actual.ID) + " || ':' || CAST(row_number() OVER () AS VARCHAR)"
	eproj := []string{idE + " AS expected_row_id", jsonKey(rawE) + " AS expected_raw_key"}
	aproj := []string{idA + " AS actual_row_id", jsonKey(rawA) + " AS actual_raw_key"}
	for i := range keys {
		eproj = append(eproj, ek[i]+" AS "+quoteIdent(keyAlias("e", i)))
		aproj = append(aproj, ak[i]+" AS "+quoteIdent(keyAlias("a", i)))
	}
	for i, f := range fields {
		e := fieldExpression(f.expected, f.expectedExpression)
		a := fieldExpression(f.actual, f.actualExpression)
		eproj = append(eproj, e+" AS "+quoteIdent("ef_"+strconv.Itoa(i)))
		aproj = append(aproj, a+" AS "+quoteIdent("af_"+strconv.Itoa(i)))
	}
	baseE := "SELECT " + strings.Join(eproj, ", ") + " FROM " + SnapshotSource(expected.SnapshotPath)
	baseA := "SELECT " + strings.Join(aproj, ", ") + " FROM " + SnapshotSource(actual.SnapshotPath)
	groupsE := "e_k0"
	groupsA := "a_k0"
	for i := 1; i < len(keys); i++ {
		groupsE += ", e_k" + strconv.Itoa(i)
		groupsA += ", a_k" + strconv.Itoa(i)
	}
	profileE := "SELECT " + groupsE + ", count(*) AS row_count, list(expected_row_id ORDER BY expected_row_id) AS expected_row_ids, min(expected_raw_key) AS expected_raw_key FROM expected GROUP BY " + groupsE
	profileA := "SELECT " + groupsA + ", count(*) AS row_count, list(actual_row_id ORDER BY actual_row_id) AS actual_row_ids, min(actual_raw_key) AS actual_raw_key FROM actual GROUP BY " + groupsA
	validE := validRows("expected", keys, "pe", true)
	validA := validRows("actual", keys, "pa", false)
	join := make([]string, len(keys))
	for i := range keys {
		join[i] = "e." + quoteIdent(keyAlias("e", i)) + " IS NOT DISTINCT FROM a." + quoteIdent(keyAlias("a", i))
	}
	joinedCols := []string{"e.expected_row_id", "a.actual_row_id", "e.expected_raw_key", "a.actual_raw_key"}
	for i, k := range keys {
		typ := sqlType(expectedCols[k.expected])
		joinedCols = append(joinedCols, "CAST(e."+quoteIdent(keyAlias("e", i))+" AS "+typ+") AS "+quoteIdent("key_"+strconv.Itoa(i)), "CAST(a."+quoteIdent(keyAlias("a", i))+" AS "+typ+") AS "+quoteIdent("actual_key_"+strconv.Itoa(i)))
	}
	for i := range fields {
		joinedCols = append(joinedCols, "e."+quoteIdent("ef_"+strconv.Itoa(i)), "a."+quoteIdent("af_"+strconv.Itoa(i)))
	}
	joined := "SELECT " + strings.Join(joinedCols, ", ") + " FROM valid_expected e FULL OUTER JOIN valid_actual a ON " + strings.Join(join, " AND ")

	missing := []string{"SELECT 'missing' AS category", "NULL AS field_result"}
	for i, k := range keys {
		missing = append(missing, "j.key_"+strconv.Itoa(i)+" AS "+quoteIdent(k.expected))
	}
	missing = append(missing, "j.expected_raw_key AS expected_raw_key", "NULL AS actual_raw_key", "NULL AS field", "NULL AS expected", "NULL AS actual", "NULL AS expected_type", "NULL AS actual_type", "CAST(NULL AS DECIMAL(38,18)) AS delta", "CAST(NULL AS DECIMAL(38,18)) AS tolerance", "NULL AS reason", "NULL AS row_count", "list_value(j.expected_row_id) AS expected_row_ids", "CAST(NULL AS VARCHAR[]) AS actual_row_ids FROM joined j WHERE j.actual_row_id IS NULL")
	invalidE := invalidGroup("expected", keys, "pe", true)
	invalidA := invalidGroup("actual", keys, "pa", false)
	branches := []string{invalidE, invalidA, strings.Join(missing, ", "), "SELECT 'unexpected', NULL, " + strings.Join(keySelect("j", keys), ", ") + ", NULL, j.actual_raw_key, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, CAST(NULL AS VARCHAR[]), list_value(j.actual_row_id) FROM joined j WHERE j.expected_row_id IS NULL"}
	if include, _ := spec.Params["include_matches"].(bool); include {
		branches = append(branches, "SELECT 'match', NULL, "+strings.Join(keySelect("j", keys), ", ")+", j.expected_raw_key, j.actual_raw_key, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, list_value(j.expected_row_id), list_value(j.actual_row_id) FROM joined j WHERE j.expected_row_id IS NOT NULL AND j.actual_row_id IS NOT NULL")
	}
	for i, f := range fields {
		ev, av := "j."+quoteIdent("ef_"+strconv.Itoa(i)), "j."+quoteIdent("af_"+strconv.Itoa(i))
		result := "CASE WHEN " + ev + " IS NOT DISTINCT FROM " + av + " THEN 'equal' WHEN " + ev + " IS NULL OR " + av + " IS NULL THEN 'different'"
		if f.numeric {
			left := "abs(CAST(" + av + " AS DECIMAL(38,18)) - CAST(" + ev + " AS DECIMAL(38,18)))"
			tolerancePredicate := left + " <= CAST(" + fmt.Sprintf("%g", f.absolute) + " AS DECIMAL(38,18))"
			if f.relative != 0 {
				r := "CAST(" + fmt.Sprintf("%g", f.relative) + " AS DECIMAL(38,18))"
				tolerancePredicate = left + " <= CAST(" + fmt.Sprintf("%g", f.absolute) + " AS DECIMAL(38,18)) OR " + left + " <= " + r + " * abs(CAST(" + ev + " AS DECIMAL(38,18))) OR " + left + " <= " + r + " * abs(CAST(" + av + " AS DECIMAL(38,18)))"
			}
			result += " WHEN " + tolerancePredicate + " THEN 'tolerated'"
		}
		result += " ELSE 'different' END"
		delta, tol := "CAST(NULL AS DECIMAL(38,18))", "CAST(NULL AS DECIMAL(38,18))"
		if f.numeric {
			delta = "CASE WHEN " + ev + " IS NOT NULL AND " + av + " IS NOT NULL THEN CAST(" + av + " AS DECIMAL(38,18))-CAST(" + ev + " AS DECIMAL(38,18)) END"
			a := "CAST(" + fmt.Sprintf("%g", f.absolute) + " AS DECIMAL(38,18))"
			r := "CAST(" + fmt.Sprintf("%g", f.relative) + " AS DECIMAL(38,18))"
			tol = "CASE WHEN " + a + " >= " + r + " * abs(CAST(" + ev + " AS DECIMAL(38,18))) AND " + a + " >= " + r + " * abs(CAST(" + av + " AS DECIMAL(38,18))) THEN " + a + " WHEN abs(CAST(" + ev + " AS DECIMAL(38,18))) >= abs(CAST(" + av + " AS DECIMAL(38,18))) THEN " + r + " * abs(CAST(" + ev + " AS DECIMAL(38,18))) ELSE " + r + " * abs(CAST(" + av + " AS DECIMAL(38,18))) END"
		}
		branches = append(branches, "SELECT 'value_discrepancy', "+result+", "+strings.Join(keySelect("j", keys), ", ")+", j.expected_raw_key, j.actual_raw_key, "+quoteLiteral(f.expected)+", "+tagged(ev, typeName(expectedCols[f.expected]))+", "+tagged(av, typeName(actualCols[f.actual]))+", "+quoteLiteral(typeName(expectedCols[f.expected]))+", "+quoteLiteral(typeName(actualCols[f.actual]))+", "+delta+", "+tol+", NULL, NULL, list_value(j.expected_row_id), list_value(j.actual_row_id) FROM joined j WHERE j.expected_row_id IS NOT NULL AND j.actual_row_id IS NOT NULL AND ("+result+") IN ('tolerated','different')")
	}
	columnNames := []string{"category", "field_result"}
	for _, k := range keys {
		columnNames = append(columnNames, quoteIdent(k.expected))
	}
	columnNames = append(columnNames, "expected_raw_key", "actual_raw_key", "field", "expected", "actual", "expected_type", "actual_type", "delta", "tolerance", "reason", "row_count", "expected_row_ids", "actual_row_ids")
	orderKeys := make([]string, len(keys))
	for i, k := range keys {
		orderKeys[i] = quoteIdent(k.expected)
	}
	return "WITH expected AS (" + baseE + "), actual AS (" + baseA + "), expected_profile AS (" + profileE + "), actual_profile AS (" + profileA + "), valid_expected AS (" + validE + "), valid_actual AS (" + validA + "), joined AS (" + joined + ") SELECT * FROM (" + strings.Join(branches, " UNION ALL ") + ") AS findings(" + strings.Join(columnNames, ", ") + ") ORDER BY category, " + strings.Join(orderKeys, ", ") + ", field, expected_row_ids, actual_row_ids", nil
}

type compareMapping struct{ expected, actual, normalization, cast string }
type compareField struct {
	expected, actual, expectedExpression, actualExpression string
	absolute, relative                                     float64
	numeric                                                bool
}

func compareMappings(raw any, label string) ([]compareMapping, error) {
	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		return nil, fmt.Errorf("compare: params.%ss needs at least one mapping", label)
	}
	out := make([]compareMapping, 0, len(list))
	for i, v := range list {
		m, ok := v.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("compare: params.%s[%d] must be a mapping", label, i)
		}
		e, _ := m["expected"].(string)
		a, _ := m["actual"].(string)
		if e == "" {
			e, _ = m["left"].(string)
		}
		if a == "" {
			a, _ = m["right"].(string)
		}
		if e == "" || a == "" {
			return nil, fmt.Errorf("compare: params.%s[%d] needs expected and actual", label, i)
		}
		n, _ := m["normalization"].(string)
		c, _ := m["cast"].(string)
		out = append(out, compareMapping{e, a, n, c})
	}
	return out, nil
}
func compareFields(raw any) ([]compareField, error) {
	if raw == nil {
		return nil, nil
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("compare: params.fields must be a list")
	}
	out := make([]compareField, 0, len(list))
	for i, v := range list {
		m, ok := v.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("compare: params.fields[%d] must be a mapping", i)
		}
		e, _ := m["expected"].(string)
		a, _ := m["actual"].(string)
		if e == "" {
			e, _ = m["left"].(string)
		}
		if a == "" {
			a, _ = m["right"].(string)
		}
		if e == "" || a == "" {
			return nil, fmt.Errorf("compare: params.fields[%d] needs expected and actual", i)
		}
		f := compareField{expected: e, actual: a}
		f.absolute = numberParam(m, "absolute")
		f.relative = numberParam(m, "relative")
		f.expectedExpression, _ = m["expected_expression"].(string)
		f.actualExpression, _ = m["actual_expression"].(string)
		out = append(out, f)
	}
	return out, nil
}
func numberParam(m map[string]any, k string) float64 {
	switch n := m[k].(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	}
	return 0
}
func stringSet(raw any) map[string]bool {
	out := map[string]bool{}
	if list, ok := raw.([]any); ok {
		for _, v := range list {
			if s, ok := v.(string); ok {
				out[s] = true
			}
		}
	}
	return out
}
func hasColumn(cols []domain.Column, name string) bool {
	for _, c := range cols {
		if c.Name == name {
			return true
		}
	}
	return false
}
func columnMap(cols []domain.Column) map[string]domain.Column {
	out := map[string]domain.Column{}
	for _, c := range cols {
		out[c.Name] = c
	}
	return out
}
func sqlType(c domain.Column) string {
	switch c.Type {
	case domain.ColumnTypeInteger:
		return "BIGINT"
	case domain.ColumnTypeFloat:
		return "DECIMAL(38,18)"
	case domain.ColumnTypeBoolean:
		return "BOOLEAN"
	case domain.ColumnTypeDate:
		return "DATE"
	}
	return "VARCHAR"
}
func typeName(c domain.Column) string {
	if c.DBType != "" {
		return c.DBType
	}
	return string(c.Type)
}
func normalizeKey(expr, n, cast string, _ bool) string {
	if cast != "" {
		expr = "CAST(" + expr + " AS " + cast + ")"
	}
	switch n {
	case "trim":
		return "trim(CAST(" + expr + " AS VARCHAR))"
	case "lowercase":
		return "lower(CAST(" + expr + " AS VARCHAR))"
	case "uppercase":
		return "upper(CAST(" + expr + " AS VARCHAR))"
	}
	return expr
}
func jsonKey(parts []string) string {
	xs := make([]string, len(parts))
	for i, p := range parts {
		xs[i] = "CAST(" + p + " AS VARCHAR)"
	}
	return "CAST(to_json([" + strings.Join(xs, ", ") + "]) AS VARCHAR)"
}
func fieldExpression(name, expression string) string {
	if expression != "" {
		return expression
	}
	return quoteIdent(name)
}
func tagged(expr, typ string) string {
	return "CASE WHEN " + expr + " IS NULL THEN NULL ELSE " + quoteLiteral(typ) + " || ':' || CAST(" + expr + " AS VARCHAR) END"
}
func keySelect(alias string, keys []compareMapping) []string {
	out := make([]string, len(keys))
	for i := range keys {
		out[i] = "j.key_" + strconv.Itoa(i)
	}
	return out
}

func keyAliasSide(expected bool, i int) string {
	if expected {
		return "e_k" + strconv.Itoa(i)
	}
	return "a_k" + strconv.Itoa(i)
}

func nullAny(parts []string) string {
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = p + " IS NULL"
	}
	return strings.Join(out, " OR ")
}

func invalidGroup(side string, keys []compareMapping, alias string, expected bool) string {
	parts := make([]string, len(keys))
	for i := range keys {
		parts[i] = alias + "." + quoteIdent(keyAliasSide(expected, i))
	}
	out := []string{"SELECT 'duplicate_key' AS category", "NULL AS field_result"}
	for i, k := range keys {
		out = append(out, parts[i]+" AS "+quoteIdent(k.expected))
	}
	reason := "CASE WHEN " + nullAny(parts) + " THEN 'null_key' ELSE 'duplicate' END"
	if expected {
		out = append(out, alias+".expected_raw_key AS expected_raw_key", "NULL AS actual_raw_key")
	} else {
		out = append(out, "NULL AS expected_raw_key", alias+".actual_raw_key AS actual_raw_key")
	}
	out = append(out, "NULL AS field", "NULL AS expected", "NULL AS actual", "NULL AS expected_type", "NULL AS actual_type", "CAST(NULL AS DECIMAL(38,18)) AS delta", "CAST(NULL AS DECIMAL(38,18)) AS tolerance", reason+" AS reason", alias+".row_count AS row_count")
	if expected {
		out = append(out, alias+".expected_row_ids AS expected_row_ids", "CAST(NULL AS VARCHAR[]) AS actual_row_ids")
	} else {
		out = append(out, "CAST(NULL AS VARCHAR[]) AS expected_row_ids", alias+".actual_row_ids AS actual_row_ids")
	}
	profile := "expected_profile"
	if !expected {
		profile = "actual_profile"
	}
	return strings.Join(out, ", ") + " FROM " + profile + " " + alias + " WHERE " + alias + ".row_count > 1 OR " + nullAny(parts)
}

func validRows(source string, keys []compareMapping, alias string, expected bool) string {
	prefix := "e"
	profile := "expected_profile"
	keyPrefix := "e_k"
	if !expected {
		prefix, profile, keyPrefix = "a", "actual_profile", "a_k"
	}
	conds := make([]string, len(keys))
	joins := make([]string, len(keys))
	for i := range keys {
		col := prefix + "." + quoteIdent(keyPrefix+strconv.Itoa(i))
		prof := alias + "." + quoteIdent(keyPrefix+strconv.Itoa(i))
		conds[i] = col + " IS NOT NULL"
		joins[i] = col + " IS NOT DISTINCT FROM " + prof
	}
	return "SELECT " + prefix + ".* FROM " + source + " " + prefix + " JOIN " + profile + " " + alias + " ON " + strings.Join(joins, " AND ") + " WHERE " + alias + ".row_count = 1 AND " + strings.Join(conds, " AND ")
}
