package duckdb

import (
	"fmt"
	"strings"

	"datamancer/src/backend/domain"
)

// CompareRelation compiles the initial, duplicate-safe compare contract. Values
// are rendered as text in findings, while equality and numeric tolerance are
// evaluated by DuckDB before rendering.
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
			if keyExpected[c.Name] || ignored[c.Name] {
				continue
			}
			if hasColumn(actual.Columns, c.Name) {
				fields = append(fields, compareField{expected: c.Name, actual: c.Name})
			}
		}
	}
	if len(fields) == 0 {
		return "", fmt.Errorf("compare: no comparable fields remain after keys and ignore")
	}
	joins := make([]string, len(keys))
	for i := range keys {
		joins[i] = "e." + quoteIdent("k"+fmt.Sprint(i)) + " = a." + quoteIdent("k"+fmt.Sprint(i))
	}
	ekeys, akeys := make([]string, len(keys)), make([]string, len(keys))
	for i, k := range keys {
		ekeys[i] = quoteIdent(k.expected) + " AS " + quoteIdent("k"+fmt.Sprint(i))
		akeys[i] = quoteIdent(k.actual) + " AS " + quoteIdent("k"+fmt.Sprint(i))
	}
	eproj := append([]string{"row_number() OVER () AS expected_row_id"}, ekeys...)
	aproj := append([]string{"row_number() OVER () AS actual_row_id"}, akeys...)
	keyParts := make([]string, len(keys))
	for i := range keys {
		keyParts[i] = quoteIdent("k" + fmt.Sprint(i))
	}
	keyPartition := strings.Join(keyParts, ", ")
	eproj = append(eproj, "count(*) OVER (PARTITION BY "+keyPartition+") AS expected_key_count")
	aproj = append(aproj, "count(*) OVER (PARTITION BY "+keyPartition+") AS actual_key_count")
	for _, f := range fields {
		eproj = append(eproj, quoteIdent(f.expected)+" AS "+quoteIdent("ef_"+f.expected))
		aproj = append(aproj, quoteIdent(f.actual)+" AS "+quoteIdent("af_"+f.actual))
	}
	ebase := "SELECT " + strings.Join(eproj, ", ") + " FROM " + SnapshotSource(expected.SnapshotPath)
	abase := "SELECT " + strings.Join(aproj, ", ") + " FROM " + SnapshotSource(actual.SnapshotPath)
	jcols := []string{"e.expected_row_id", "a.actual_row_id"}
	for i := range keys {
		jcols = append(jcols, "e."+quoteIdent("k"+fmt.Sprint(i))+" AS "+quoteIdent("e_"+fmt.Sprint(i)), "a."+quoteIdent("k"+fmt.Sprint(i))+" AS "+quoteIdent("a_"+fmt.Sprint(i)))
	}
	for _, f := range fields {
		jcols = append(jcols, "e."+quoteIdent("ef_"+f.expected), "a."+quoteIdent("af_"+f.actual))
	}
	joined := "SELECT " + strings.Join(jcols, ", ") + " FROM (SELECT * FROM expected WHERE expected_key_count = 1 AND " + nonNullKeys("", keys) + ") e FULL OUTER JOIN (SELECT * FROM actual WHERE actual_key_count = 1 AND " + nonNullKeys("", keys) + ") a ON " + strings.Join(joins, " AND ")
	// The joined projection aliases each key twice; use the expected key first and
	// the actual key as a fallback for one-sided records.
	keyOut := keyFallbacks(keys)
	base := "category, field_result, " + strings.Join(keyOut, ", ") + ", field, expected, actual, delta, tolerance, reason, expected_row_id, actual_row_id"
	duplicateExpected := "SELECT 'duplicate_key', NULL, " + strings.Join(keyParts, ", ") + ", NULL, NULL, NULL, NULL, NULL, CASE WHEN " + nullKeyPredicate("", keys) + " THEN 'null_key' ELSE 'duplicate' END, min(expected_row_id), NULL FROM expected GROUP BY " + keyPartition + " HAVING count(*) > 1 OR " + nullKeyPredicate("", keys)
	duplicateActual := "SELECT 'duplicate_key', NULL, " + strings.Join(keyParts, ", ") + ", NULL, NULL, NULL, NULL, NULL, CASE WHEN " + nullKeyPredicate("", keys) + " THEN 'null_key' ELSE 'duplicate' END, NULL, min(actual_row_id) FROM actual GROUP BY " + keyPartition + " HAVING count(*) > 1 OR " + nullKeyPredicate("", keys)
	branches := []string{duplicateExpected, duplicateActual,
		"SELECT 'missing', NULL, " + strings.Join(keyFallbacksForSide(keys, "j", true), ", ") + ", NULL, NULL, NULL, NULL, NULL, NULL, j.expected_row_id, NULL FROM joined j WHERE j.actual_row_id IS NULL",
		"SELECT 'unexpected', NULL, " + strings.Join(keyFallbacksForSide(keys, "j", false), ", ") + ", NULL, NULL, NULL, NULL, NULL, NULL, NULL, j.actual_row_id FROM joined j WHERE j.expected_row_id IS NULL",
	}
	includeMatches, _ := spec.Params["include_matches"].(bool)
	if includeMatches {
		branches = append(branches, "SELECT 'match', NULL, "+strings.Join(keyFallbacksForSide(keys, "j", true), ", ")+", NULL, NULL, NULL, NULL, NULL, NULL, j.expected_row_id, j.actual_row_id FROM joined j WHERE j.expected_row_id IS NOT NULL AND j.actual_row_id IS NOT NULL")
	}
	for _, f := range fields {
		ev, av := "j."+quoteIdent("ef_"+f.expected), "j."+quoteIdent("af_"+f.actual)
		result := "CASE WHEN " + ev + " IS NOT DISTINCT FROM " + av + " THEN 'equal' WHEN " + ev + " IS NULL OR " + av + " IS NULL THEN 'different'"
		absTol, relTol := tolerance(f)
		if absTol != "0" || relTol != "0" {
			result += " WHEN abs(" + av + " - " + ev + ") <= greatest(" + absTol + ", " + relTol + " * greatest(abs(" + ev + "), abs(" + av + "))) THEN 'tolerated'"
		}
		result += " ELSE 'different' END"
		branches = append(branches, "SELECT 'value_discrepancy', "+result+", "+strings.Join(keyFallbacksForSide(keys, "j", true), ", ")+", "+quoteLiteral(f.expected)+", CAST("+ev+" AS VARCHAR), CAST("+av+" AS VARCHAR), CASE WHEN "+ev+" IS NOT NULL AND "+av+" IS NOT NULL THEN CAST("+av+" AS DOUBLE)-CAST("+ev+" AS DOUBLE) ELSE NULL END, "+effectiveTolerance(f)+", NULL, j.expected_row_id, j.actual_row_id FROM joined j WHERE j.expected_row_id IS NOT NULL AND j.actual_row_id IS NOT NULL AND ("+result+") IN ('tolerated','different')")
	}
	return "WITH expected AS (" + ebase + "), actual AS (" + abase + "), joined AS (" + joined + ") SELECT " + base + " FROM (" + strings.Join(branches, " UNION ALL ") + ") findings(category, field_result, " + strings.Join(expectedKeyNames(keys), ", ") + ", field, expected, actual, delta, tolerance, reason, expected_row_id, actual_row_id) ORDER BY category, " + strings.Join(expectedKeyNames(keys), ", ") + ", field, expected_row_id, actual_row_id", nil
}

type compareMapping struct{ expected, actual string }
type compareField struct {
	expected, actual   string
	absolute, relative float64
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
		out = append(out, compareMapping{e, a})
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
func tolerance(f compareField) (string, string) {
	return fmt.Sprintf("%g", f.absolute), fmt.Sprintf("%g", f.relative)
}
func effectiveTolerance(f compareField) string {
	if f.absolute == 0 && f.relative == 0 {
		return "0"
	}
	return fmt.Sprintf("greatest(%g, %g * greatest(abs(CAST(j.af_%s AS DOUBLE)), abs(CAST(j.ef_%s AS DOUBLE))))", f.absolute, f.relative, f.actual, f.expected)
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
func nonNullKeys(alias string, keys []compareMapping) string {
	parts := make([]string, len(keys))
	for i := range keys {
		parts[i] = alias + "." + quoteIdent("k"+fmt.Sprint(i)) + " IS NOT NULL"
	}
	return strings.Join(parts, " AND ")
}
func nullKeyPredicate(alias string, keys []compareMapping) string {
	parts := make([]string, len(keys))
	for i := range keys {
		prefix := ""
		if alias != "" {
			prefix = alias + "."
		}
		parts[i] = prefix + quoteIdent("k"+fmt.Sprint(i)) + " IS NULL"
	}
	return strings.Join(parts, " OR ")
}

func expectedKeyNames(keys []compareMapping) []string {
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = quoteIdent(k.expected)
	}
	return out
}
func keyFallbacks(keys []compareMapping) []string { return keyFallbacksForSide(keys, "j", true) }
func keyFallbacksForSide(keys []compareMapping, alias string, expected bool) []string {
	out := make([]string, len(keys))
	for i := range keys {
		out[i] = "COALESCE(" + alias + "." + quoteIdent("e_"+fmt.Sprint(i)) + ", " + alias + "." + quoteIdent("a_"+fmt.Sprint(i)) + ")"
	}
	return out
}
