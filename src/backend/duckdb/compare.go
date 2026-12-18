package duckdb

import (
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"datamancer/src/backend/domain"
)

// CompareSummary computes compare metadata from the unfiltered comparison
// relation. It intentionally compiles with match rows enabled only for the
// metadata query; the caller's findings dataset remains independently filtered.
func (s *Store) CompareSummary(ctx context.Context, expected, actual *domain.Dataset, spec domain.TransformSpec, stepID, findingsID string) (domain.CompareSummary, error) {
	querySpec := spec
	if querySpec.Params == nil {
		querySpec.Params = map[string]any{}
	} else {
		querySpec.Params = mapsClone(querySpec.Params)
	}
	querySpec.Params["include_matches"] = true
	query, err := s.CompareRelation(expected, actual, querySpec)
	if err != nil {
		return domain.CompareSummary{}, err
	}
	view := "compare_summary_" + strings.ReplaceAll(expected.ID, "-", "_")
	if err := s.CreateViewAs(ctx, view, query); err != nil {
		return domain.CompareSummary{}, err
	}
	defer s.DropView(context.Background(), view)
	summary := domain.CompareSummary{StepID: stepID, FindingsDataset: findingsID}
	var category string
	var count, tolerated int64
	rows, err := s.DB().QueryContext(ctx, "SELECT category, count(*), count(*) FILTER (WHERE field_result = 'tolerated') FROM "+quoteIdent(view)+" GROUP BY category")
	if err != nil {
		return summary, err
	}
	defer rows.Close()
	for rows.Next() {
		if err := rows.Scan(&category, &count, &tolerated); err != nil {
			return summary, err
		}
		switch category {
		case "match":
			summary.Matched = count
		case "value_discrepancy":
			summary.Discrepant += count
			summary.Tolerated += tolerated
		case "missing":
			summary.Missing = count
		case "unexpected":
			summary.Unexpected = count
		}
	}
	if err := rows.Err(); err != nil {
		return summary, err
	}
	keys, err := compareMappings(spec.Params["keys"], "key")
	if err != nil {
		return summary, err
	}
	fields, err := compareFields(spec.Params["fields"])
	if err != nil {
		return summary, err
	}
	ignored := stringSet(spec.Params["ignore"])
	keyE, keyA := map[string]bool{}, map[string]bool{}
	for _, k := range keys {
		keyE[k.expected], keyA[k.actual] = true, true
	}
	if len(fields) == 0 {
		for _, c := range expected.Columns {
			if !keyE[c.Name] && !ignored[c.Name] && hasColumn(actual.Columns, c.Name) {
				fields = append(fields, compareField{expected: c.Name, actual: c.Name})
			}
		}
	}
	summary.FieldsCompared = int64(len(fields))
	summary.ExpectedRows, summary.ExpectedUnique, summary.ExpectedDupes, summary.ExpectedNulls, err = s.compareKeyStats(ctx, expected, keys, true)
	if err != nil {
		return summary, err
	}
	summary.ActualRows, summary.ActualUnique, summary.ActualDupes, summary.ActualNulls, err = s.compareKeyStats(ctx, actual, keys, false)
	if err != nil {
		return summary, err
	}
	mappedE, mappedA := map[string]bool{}, map[string]bool{}
	for _, f := range fields {
		mappedE[f.expected], mappedA[f.actual] = true, true
	}
	for name := range ignored {
		mappedE[name] = true
		mappedA[name] = true
	}
	for _, c := range expected.Columns {
		if !keyE[c.Name] && !mappedE[c.Name] && !hasColumn(actual.Columns, c.Name) {
			summary.OneSidedColumns = append(summary.OneSidedColumns, domain.CompareOneSidedColumn{Name: c.Name, Side: "expected"})
		}
	}
	for _, c := range actual.Columns {
		if !keyA[c.Name] && !mappedA[c.Name] && !hasColumn(expected.Columns, c.Name) {
			summary.OneSidedColumns = append(summary.OneSidedColumns, domain.CompareOneSidedColumn{Name: c.Name, Side: "actual"})
		}
	}
	slices.SortFunc(summary.OneSidedColumns, func(a, b domain.CompareOneSidedColumn) int {
		if a.Name != b.Name {
			return strings.Compare(a.Name, b.Name)
		}
		return strings.Compare(a.Side, b.Side)
	})
	return summary, nil
}

func mapsClone(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	maps.Copy(out, in)
	return out
}

func (s *Store) compareKeyStats(ctx context.Context, ds *domain.Dataset, keys []compareMapping, expected bool) (rows, unique, dupes, nulls int64, err error) {
	parts := make([]string, len(keys))
	for i, k := range keys {
		name := k.actual
		if expected {
			name = k.expected
		}
		parts[i] = normalizeKey(quoteIdent(name), k.normalization, k.cast, false)
	}
	query := "SELECT count(*), count(*) FILTER (WHERE null_key), count(*) FILTER (WHERE n = 1), count(*) FILTER (WHERE n > 1) FROM (SELECT " + strings.Join(parts, ", ") + ", (" + nullAny(parts) + ") AS null_key, count(*) OVER (PARTITION BY " + strings.Join(parts, ", ") + ") AS n FROM " + SnapshotSource(ds.SnapshotPath) + ")"
	var nullCount, uniqueCount, duplicateRows int64
	if err = s.DB().QueryRowContext(ctx, query).Scan(&rows, &nullCount, &uniqueCount, &duplicateRows); err != nil {
		return
	}
	nulls = nullCount
	unique = uniqueCount
	dupes = duplicateRows
	return
}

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
		if f.expectedExpression == "" && f.actualExpression == "" {
			if err := validateCompareTypes(expected, actual, *f, expectedCols[f.expected], actualCols[f.actual]); err != nil {
				return "", err
			}
		}
		if _, ok := expectedCols[f.expected]; !ok && f.expectedExpression == "" {
			return "", fmt.Errorf("compare: expected field column %q not found", f.expected)
		}
		if _, ok := actualCols[f.actual]; !ok && f.actualExpression == "" {
			return "", fmt.Errorf("compare: actual field column %q not found", f.actual)
		}
	}

	ek, ak := make([]string, len(keys)), make([]string, len(keys))
	for i, k := range keys {
		ek[i] = normalizeKey(quoteIdent(k.expected), k.normalization, k.cast, false)
		ak[i] = normalizeKey(quoteIdent(k.actual), k.normalization, k.cast, false)
	}
	keyAlias := func(prefix string, i int) string { return prefix + "_k" + strconv.Itoa(i) }
	idE, err := sourceRowID(expected, "expected")
	if err != nil {
		return "", err
	}
	idA, err := sourceRowID(actual, "actual")
	if err != nil {
		return "", err
	}
	eproj := []string{idE + " AS expected_row_id"}
	aproj := []string{idA + " AS actual_row_id"}
	for i := range keys {
		eproj = append(eproj, ek[i]+" AS "+quoteIdent(keyAlias("e", i)))
		aproj = append(aproj, ak[i]+" AS "+quoteIdent(keyAlias("a", i)))
		eproj = append(eproj, quoteIdent(keys[i].expected)+" AS "+quoteIdent("e_raw_k"+strconv.Itoa(i)))
		aproj = append(aproj, quoteIdent(keys[i].actual)+" AS "+quoteIdent("a_raw_k"+strconv.Itoa(i)))
	}
	for i, f := range fields {
		e := fieldExpression(f.expected, f.expectedExpression)
		a := fieldExpression(f.actual, f.actualExpression)
		eproj = append(eproj, e+" AS "+quoteIdent("ef_"+strconv.Itoa(i)))
		aproj = append(aproj, a+" AS "+quoteIdent("af_"+strconv.Itoa(i)))
	}
	baseE := "SELECT " + strings.Join(eproj, ", ") + " FROM " + SnapshotSource(expected.SnapshotPath)
	baseA := "SELECT " + strings.Join(aproj, ", ") + " FROM " + SnapshotSource(actual.SnapshotPath)
	var groupsE strings.Builder
	groupsE.WriteString("e_k0")
	groupsA := "a_k0"
	for i := 1; i < len(keys); i++ {
		groupsE.WriteString(", e_k" + strconv.Itoa(i))
		groupsA += ", a_k" + strconv.Itoa(i)
	}
	profileE := "SELECT " + groupsE.String() + ", count(*) AS row_count, list(expected_row_id ORDER BY expected_row_id) AS expected_row_ids, " + rawProfile("e", keys, true) + " FROM expected GROUP BY " + groupsE.String()
	profileA := "SELECT " + groupsA + ", count(*) AS row_count, list(actual_row_id ORDER BY actual_row_id) AS actual_row_ids, " + rawProfile("a", keys, false) + " FROM actual GROUP BY " + groupsA
	validE := validRows("expected", keys, "pe", true)
	validA := validRows("actual", keys, "pa", false)
	join := make([]string, len(keys))
	for i := range keys {
		join[i] = "e." + quoteIdent(keyAlias("e", i)) + " IS NOT DISTINCT FROM a." + quoteIdent(keyAlias("a", i))
	}
	joinedCols := []string{"e.expected_row_id", "a.actual_row_id"}
	for i, k := range keys {
		typ := sqlType(expectedCols[k.expected])
		joinedCols = append(joinedCols, "CAST(e."+quoteIdent(keyAlias("e", i))+" AS "+typ+") AS "+quoteIdent("key_"+strconv.Itoa(i)), "CAST(a."+quoteIdent(keyAlias("a", i))+" AS "+typ+") AS "+quoteIdent("actual_key_"+strconv.Itoa(i)))
		joinedCols = append(joinedCols, "e."+quoteIdent("e_raw_k"+strconv.Itoa(i))+" AS "+quoteIdent("expected_raw_k"+strconv.Itoa(i)), "a."+quoteIdent("a_raw_k"+strconv.Itoa(i))+" AS "+quoteIdent("actual_raw_k"+strconv.Itoa(i)))
	}
	for i := range fields {
		joinedCols = append(joinedCols, "e."+quoteIdent("ef_"+strconv.Itoa(i)), "a."+quoteIdent("af_"+strconv.Itoa(i)))
	}
	joined := "SELECT " + strings.Join(joinedCols, ", ") + " FROM valid_expected e FULL OUTER JOIN valid_actual a ON " + strings.Join(join, " AND ")

	missing := []string{"SELECT 'missing' AS category", "NULL AS field_result"}
	for i, k := range keys {
		missing = append(missing, "j.key_"+strconv.Itoa(i)+" AS "+quoteIdent(k.expected))
	}
	missing = append(missing, rawKey("j", keys, true)+" AS expected_raw_key", rawKey("j", keys, false)+" AS actual_raw_key", "NULL AS field", "NULL AS expected", "NULL AS actual", "NULL AS expected_type", "NULL AS actual_type", "CAST(NULL AS DECIMAL(38,18)) AS delta", "CAST(NULL AS DECIMAL(38,18)) AS tolerance", "NULL AS reason", "NULL AS row_count", "list_value(j.expected_row_id) AS expected_row_ids", "CAST(NULL AS VARCHAR[]) AS actual_row_ids FROM joined j WHERE j.actual_row_id IS NULL")
	invalidE := invalidGroup("expected", keys, "pe", true)
	invalidA := invalidGroup("actual", keys, "pa", false)
	branches := []string{invalidE, invalidA, strings.Join(missing, ", "), "SELECT 'unexpected', NULL, " + strings.Join(keySelect("j", keys), ", ") + ", " + rawKey("j", keys, true) + ", " + rawKey("j", keys, false) + ", NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, CAST(NULL AS VARCHAR[]), list_value(j.actual_row_id) FROM joined j WHERE j.expected_row_id IS NULL"}
	if include, _ := spec.Params["include_matches"].(bool); include {
		branches = append(branches, "SELECT 'match', NULL, "+strings.Join(keySelect("j", keys), ", ")+", "+rawKey("j", keys, true)+", "+rawKey("j", keys, false)+", NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, list_value(j.expected_row_id), list_value(j.actual_row_id) FROM joined j WHERE j.expected_row_id IS NOT NULL AND j.actual_row_id IS NOT NULL")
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
		branches = append(branches, "SELECT 'value_discrepancy', "+result+", "+strings.Join(keySelect("j", keys), ", ")+", "+rawKey("j", keys, true)+", "+rawKey("j", keys, false)+", "+quoteLiteral(f.expected)+", "+tagged(ev, typeName(expectedCols[f.expected]))+", "+tagged(av, typeName(actualCols[f.actual]))+", "+quoteLiteral(typeName(expectedCols[f.expected]))+", "+quoteLiteral(typeName(actualCols[f.actual]))+", "+delta+", "+tol+", NULL, NULL, list_value(j.expected_row_id), list_value(j.actual_row_id) FROM joined j WHERE j.expected_row_id IS NOT NULL AND j.actual_row_id IS NOT NULL AND ("+result+") IN ('tolerated','different')")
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
	expected, actual, expectedExpression, actualExpression, timezone string
	absolute, relative                                               float64
	numeric                                                          bool
}

func CompareCastTypeAllowed(name string) bool {
	_, ok := castTypes[name]
	return ok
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
		c, hasCast := m["cast"].(string)
		if _, present := m["cast"]; present && (!hasCast || !CompareCastTypeAllowed(c)) {
			return nil, fmt.Errorf("compare: params.%s[%d].cast must be one of string, integer, float, boolean, date", label, i)
		}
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
	seenExpected, seenActual := map[string]bool{}, map[string]bool{}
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
		if seenExpected[e] {
			return nil, fmt.Errorf("compare: params.fields[%d] expected field is mapped more than once", i)
		}
		if seenActual[a] {
			return nil, fmt.Errorf("compare: params.fields[%d] actual field is mapped more than once", i)
		}
		seenExpected[e], seenActual[a] = true, true
		f := compareField{expected: e, actual: a}
		var err error
		if f.absolute, err = numberParam(m, "absolute"); err != nil {
			return nil, fmt.Errorf("compare: params.fields[%d].absolute: %w", i, err)
		}
		if f.relative, err = numberParam(m, "relative"); err != nil {
			return nil, fmt.Errorf("compare: params.fields[%d].relative: %w", i, err)
		}
		f.expectedExpression, _ = m["expected_expression"].(string)
		f.actualExpression, _ = m["actual_expression"].(string)
		f.timezone, _ = m["timezone"].(string)
		out = append(out, f)
	}
	return out, nil
}
func numberParam(m map[string]any, k string) (float64, error) {
	v, ok := m[k]
	if !ok {
		return 0, nil
	}
	var n float64
	switch value := v.(type) {
	case float64:
		n = value
	case int:
		n = float64(value)
	case int64:
		n = float64(value)
	case uint64:
		n = float64(value)
	default:
		return 0, fmt.Errorf("tolerance must be a finite number greater than or equal to zero")
	}
	if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 {
		return 0, fmt.Errorf("tolerance must be a finite number greater than or equal to zero")
	}
	return n, nil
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
func sourceRowID(ds *domain.Dataset, side string) (string, error) {
	// A lineage break takes precedence over any stale sourceOrdinal marker.
	// The persisted ordinal is trustworthy only when no operation has broken
	// the imported row identity contract.
	if ds.Meta != nil && ds.Meta["lineageBrokenBy"] != "" {
		return "", fmt.Errorf("compare: %s dataset lost source row identity at %s step", side, ds.Meta["lineageBrokenBy"])
	}
	if ds.Meta == nil || ds.Meta["sourceOrdinal"] != "true" {
		return "", fmt.Errorf("compare: %s dataset is missing verified source row identity", side)
	}
	return quoteLiteral(side+":") + " || CAST(" + quoteIdent(SourceOrdinalColumn) + " AS VARCHAR)", nil
}

func validateCompareTypes(expected, actual *domain.Dataset, field compareField, ec, ac domain.Column) error {
	if !compatibleCompareTypes(ec, ac) {
		return fmt.Errorf("compare: field %q has incompatible types %s and %s", field.expected, typeName(ec), typeName(ac))
	}
	naive := expected.Meta != nil && expected.Meta["temporal:"+field.expected] == "naive"
	naive = naive || actual.Meta != nil && actual.Meta["temporal:"+field.actual] == "naive"
	naive = naive || strings.Contains(strings.ToUpper(ec.DBType), "TIMESTAMP") || strings.Contains(strings.ToUpper(ac.DBType), "TIMESTAMP")
	if naive && field.timezone == "" {
		return fmt.Errorf("compare: field %q contains a naive timestamp; declare a timezone policy", field.expected)
	}
	return nil
}

func compatibleCompareTypes(expected, actual domain.Column) bool {
	if expected.Type == actual.Type {
		return true
	}
	integer := func(t domain.ColumnType) bool { return t == domain.ColumnTypeInteger }
	numeric := func(t domain.ColumnType) bool { return t == domain.ColumnTypeInteger || t == domain.ColumnTypeFloat }
	return numeric(expected.Type) && numeric(actual.Type) && (integer(expected.Type) || integer(actual.Type))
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
func fieldExpression(name, expression string) string {
	if expression != "" {
		return expression
	}
	return quoteIdent(name)
}
func tagged(expr, typ string) string {
	return "CASE WHEN " + expr + " IS NULL THEN NULL ELSE " + quoteLiteral(typ) + " || ':' || CAST(" + expr + " AS VARCHAR) END"
}
func rawProfile(prefix string, keys []compareMapping, expected bool) string {
	parts := make([]string, len(keys))
	rowID := "expected_row_id"
	if prefix == "a" {
		rowID = "actual_row_id"
	}
	for i := range keys {
		parts[i] = "list(" + quoteIdent(prefix+"_raw_k"+strconv.Itoa(i)) + " ORDER BY " + quoteIdent(rowID) + ")[1] AS " + quoteIdent(prefix+"_raw_k"+strconv.Itoa(i))
	}
	return strings.Join(parts, ", ")
}

func rawKeyProfile(alias string, keys []compareMapping, expected bool) string {
	prefix := "e"
	if !expected {
		prefix = "a"
	}
	parts := make([]string, len(keys))
	for i := range keys {
		parts[i] = "CAST(" + alias + "." + quoteIdent(prefix+"_raw_k"+strconv.Itoa(i)) + " AS VARCHAR)"
	}
	return "CAST(to_json(list_value(" + strings.Join(parts, ", ") + ")) AS VARCHAR)"
}

func rawKey(alias string, keys []compareMapping, expected bool) string {
	prefix := "expected_raw_k"
	if !expected {
		prefix = "actual_raw_k"
	}
	parts := make([]string, len(keys))
	for i := range keys {
		parts[i] = "CAST(" + alias + "." + quoteIdent(prefix+strconv.Itoa(i)) + " AS VARCHAR)"
	}
	return "CAST(to_json(list_value(" + strings.Join(parts, ", ") + ")) AS VARCHAR)"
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
	rawExpected, rawActual := "CAST(NULL AS VARCHAR)", "CAST(NULL AS VARCHAR)"
	if expected {
		rawExpected = rawKeyProfile(alias, keys, true)
	} else {
		rawActual = rawKeyProfile(alias, keys, false)
	}
	out = append(out, rawExpected+" AS expected_raw_key", rawActual+" AS actual_raw_key", "NULL AS field", "NULL AS expected", "NULL AS actual", "NULL AS expected_type", "NULL AS actual_type", "CAST(NULL AS DECIMAL(38,18)) AS delta", "CAST(NULL AS DECIMAL(38,18)) AS tolerance", reason+" AS reason", alias+".row_count AS row_count")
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
