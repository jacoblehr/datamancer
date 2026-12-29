package duckdb

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"datamancer/src/backend/domain"
)

// CompareSummary computes compare metadata from the unfiltered comparison
// relation. It intentionally compiles with match rows enabled only for the
// metadata query; the caller's findings dataset remains independently filtered.
func (s *Store) CompareSummary(ctx context.Context, expected, actual *domain.Dataset, spec domain.CompareSpec) (domain.CompareSummary, error) {
	spec.IncludeMatches = true
	query, err := s.CompareRelation(expected, actual, spec)
	if err != nil {
		return domain.CompareSummary{}, err
	}
	view := "compare_summary_" + strings.ReplaceAll(expected.ID, "-", "_")
	if err := s.CreateViewAs(ctx, view, query); err != nil {
		return domain.CompareSummary{}, err
	}
	defer s.DropView(context.Background(), view)
	var summary domain.CompareSummary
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
		case domain.CompareMatch:
			summary.Matched = count
		case domain.CompareValueDiscrepancy:
			summary.Discrepant += count
			summary.Tolerated += tolerated
		case domain.CompareMissing:
			summary.Missing = count
		case domain.CompareUnexpected:
			summary.Unexpected = count
		}
	}
	if err := rows.Err(); err != nil {
		return summary, err
	}
	keys, fields := spec.Keys, comparedFields(spec, expected, actual)
	keyE, keyA := map[string]bool{}, map[string]bool{}
	for _, k := range keys {
		summary.KeyColumns = append(summary.KeyColumns, k.Expected)
		keyE[k.Expected], keyA[k.Actual] = true, true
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
		summary.ComparedFields = append(summary.ComparedFields, f.Expected)
		mappedE[f.Expected], mappedA[f.Actual] = true, true
	}
	for _, c := range expected.Columns {
		if !keyE[c.Name] && !mappedE[c.Name] {
			summary.ExcludedColumns = append(summary.ExcludedColumns, domain.CompareOneSidedColumn{Name: c.Name, Side: "expected"})
		}
	}
	for _, c := range actual.Columns {
		if !keyA[c.Name] && !mappedA[c.Name] {
			summary.ExcludedColumns = append(summary.ExcludedColumns, domain.CompareOneSidedColumn{Name: c.Name, Side: "actual"})
		}
	}
	for _, name := range spec.Ignore {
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

// comparedFields is spec.Fields or, when none are mapped, every same-named
// column that is neither a key nor ignored.
func comparedFields(spec domain.CompareSpec, expected, actual *domain.Dataset) []domain.CompareField {
	if len(spec.Fields) > 0 {
		return spec.Fields
	}
	var fields []domain.CompareField
	for _, c := range expected.Columns {
		isKey := slices.ContainsFunc(spec.Keys, func(k domain.CompareKey) bool { return k.Expected == c.Name })
		if !isKey && !slices.Contains(spec.Ignore, c.Name) && hasColumn(actual.Columns, c.Name) {
			fields = append(fields, domain.CompareField{Expected: c.Name, Actual: c.Name})
		}
	}
	return fields
}

func (s *Store) compareKeyStats(ctx context.Context, ds *domain.Dataset, keys []domain.CompareKey, expected bool) (rows, unique, dupes, nulls int64, err error) {
	parts := make([]string, len(keys))
	for i, k := range keys {
		name := k.Actual
		if expected {
			name = k.Expected
		}
		parts[i] = normalizeKey(quoteIdent(name), k)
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
func (s *Store) CompareRelation(expected, actual *domain.Dataset, spec domain.CompareSpec) (string, error) {
	keys, fields := spec.Keys, comparedFields(spec, expected, actual)
	if len(fields) == 0 {
		return "", fmt.Errorf("compare: no comparable fields remain after keys and ignore")
	}

	expectedCols, actualCols := columnMap(expected.Columns), columnMap(actual.Columns)
	for _, k := range keys {
		if _, ok := expectedCols[k.Expected]; !ok {
			return "", fmt.Errorf("compare: expected key column %q not found", k.Expected)
		}
		if _, ok := actualCols[k.Actual]; !ok {
			return "", fmt.Errorf("compare: actual key column %q not found", k.Actual)
		}
	}
	if err := s.checkZonedKeys(expected, actual, keys, fields); err != nil {
		return "", err
	}
	// Outside UTC, each side of a field is compared by its UTC reading.
	zonedSides := make([][2]*zonedSide, len(fields))
	numeric, exact := make([]bool, len(fields)), make([]bool, len(fields))
	floatE, floatA := make([]bool, len(fields)), make([]bool, len(fields))
	for i, f := range fields {
		if f.ExpectedExpression != "" {
			if _, err := CheckSQLExpression(f.ExpectedExpression); err != nil {
				return "", fmt.Errorf("compare: expected field %q expression: %w", f.Expected, err)
			}
		}
		if f.ActualExpression != "" {
			if _, err := CheckSQLExpression(f.ActualExpression); err != nil {
				return "", fmt.Errorf("compare: actual field %q expression: %w", f.Actual, err)
			}
		}
		if c, ok := expectedCols[f.Expected]; ok {
			numeric[i] = isNumericType(c.Type)
		}
		if f.ExpectedExpression == "" && f.ActualExpression == "" {
			if err := validateCompareTypes(expected, actual, f, expectedCols[f.Expected], actualCols[f.Actual]); err != nil {
				return "", err
			}
		}
		if _, ok := expectedCols[f.Expected]; !ok && f.ExpectedExpression == "" {
			return "", fmt.Errorf("compare: expected field column %q not found", f.Expected)
		}
		if _, ok := actualCols[f.Actual]; !ok && f.ActualExpression == "" {
			return "", fmt.Errorf("compare: actual field column %q not found", f.Actual)
		}
		if nonUTCZone(f.Timezone) != "" {
			var err error
			sides := [2]compareSide{
				{dataset: expected, name: f.Expected, expression: f.ExpectedExpression, column: expectedCols[f.Expected], role: "expected"},
				{dataset: actual, name: f.Actual, expression: f.ActualExpression, column: actualCols[f.Actual], role: "actual"},
			}
			for side := range sides {
				if zonedSides[i][side], err = s.zonedValue(sides[side], f); err != nil {
					return "", err
				}
			}
		}
		if f.ExpectedExpression == "" && f.ActualExpression == "" {
			continue
		}
		// An expression decides its side's type, so the column's type no longer says
		// whether this field is compared as a number.
		et, eDBType, eFloat, err := s.sideType(expected, expectedCols[f.Expected], f.Expected, f.ExpectedExpression)
		if err != nil {
			return "", fmt.Errorf("compare: expected field %q expression: %w", f.Expected, err)
		}
		at, aDBType, aFloat, err := s.sideType(actual, actualCols[f.Actual], f.Actual, f.ActualExpression)
		if err != nil {
			return "", fmt.Errorf("compare: actual field %q expression: %w", f.Actual, err)
		}
		timed := sideHasTime(expected, expectedCols[f.Expected], f.Expected, f.ExpectedExpression, eDBType) ||
			sideHasTime(actual, actualCols[f.Actual], f.Actual, f.ActualExpression, aDBType)
		if timed && f.Timezone == "" {
			return "", missingTimezone(f)
		}
		both := isNumericType(et) && isNumericType(at)
		if (f.Absolute != 0 || f.Relative != 0) && !both {
			return "", fmt.Errorf("compare: field %q has a tolerance, but its two sides do not both read as numbers; remove the tolerance or read both as numbers", f.Expected)
		}
		// A number against text is also compared exactly, or fails: DuckDB's own
		// cast would round the text to the number's type.
		exact[i] = both || (isNumericType(et) && at == domain.ColumnTypeString) || (isNumericType(at) && et == domain.ColumnTypeString)
		numeric[i] = exact[i]
		floatE[i], floatA[i] = eFloat, aFloat
	}

	ek, ak := make([]string, len(keys)), make([]string, len(keys))
	for i, k := range keys {
		ek[i] = normalizeKey(quoteIdent(k.Expected), k)
		ak[i] = normalizeKey(quoteIdent(k.Actual), k)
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
		eproj = append(eproj, quoteIdent(keys[i].Expected)+" AS "+quoteIdent("e_raw_k"+strconv.Itoa(i)))
		aproj = append(aproj, quoteIdent(keys[i].Actual)+" AS "+quoteIdent("a_raw_k"+strconv.Itoa(i)))
	}
	for i, f := range fields {
		e := fieldExpression(f.Expected, f.ExpectedExpression)
		a := fieldExpression(f.Actual, f.ActualExpression)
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
	profileE := "SELECT " + groupsE.String() + ", count(*) AS row_count, list(expected_row_id ORDER BY expected_row_id) AS expected_row_ids, " + rawProfile(keys, true) + " FROM expected GROUP BY " + groupsE.String()
	profileA := "SELECT " + groupsA + ", count(*) AS row_count, list(actual_row_id ORDER BY actual_row_id) AS actual_row_ids, " + rawProfile(keys, false) + " FROM actual GROUP BY " + groupsA
	validE := validRows("expected", keys, "pe", true)
	validA := validRows("actual", keys, "pa", false)
	join := make([]string, len(keys))
	for i := range keys {
		join[i] = "e." + quoteIdent(keyAlias("e", i)) + " IS NOT DISTINCT FROM a." + quoteIdent(keyAlias("a", i))
	}
	joinedCols := []string{"e.expected_row_id", "a.actual_row_id"}
	for i, k := range keys {
		typ := sqlType(expectedCols[k.Expected])
		joinedCols = append(joinedCols, "CAST(e."+quoteIdent(keyAlias("e", i))+" AS "+typ+") AS "+quoteIdent("key_"+strconv.Itoa(i)), "CAST(a."+quoteIdent(keyAlias("a", i))+" AS "+typ+") AS "+quoteIdent("actual_key_"+strconv.Itoa(i)))
		joinedCols = append(joinedCols, "e."+quoteIdent("e_raw_k"+strconv.Itoa(i))+" AS "+quoteIdent("expected_raw_k"+strconv.Itoa(i)), "a."+quoteIdent("a_raw_k"+strconv.Itoa(i))+" AS "+quoteIdent("actual_raw_k"+strconv.Itoa(i)))
	}
	for i := range fields {
		joinedCols = append(joinedCols, "e."+quoteIdent("ef_"+strconv.Itoa(i)), "a."+quoteIdent("af_"+strconv.Itoa(i)))
	}
	joined := "SELECT " + strings.Join(joinedCols, ", ") + " FROM valid_expected e FULL OUTER JOIN valid_actual a ON " + strings.Join(join, " AND ")

	missing := []string{"SELECT 'missing' AS category", "NULL AS field_result"}
	for i, k := range keys {
		missing = append(missing, "j.key_"+strconv.Itoa(i)+" AS "+quoteIdent(k.Expected))
	}
	missing = append(missing, rawKey("j", keys, true)+" AS expected_raw_key", rawKey("j", keys, false)+" AS actual_raw_key", "NULL AS field", "NULL AS expected", "NULL AS actual", "NULL AS expected_type", "NULL AS actual_type", "CAST(NULL AS DECIMAL(38,18)) AS delta", "CAST(NULL AS DECIMAL(38,18)) AS tolerance", "NULL AS reason", "NULL AS row_count", "list_value(j.expected_row_id) AS expected_row_ids", "CAST(NULL AS VARCHAR[]) AS actual_row_ids FROM joined j WHERE j.actual_row_id IS NULL")
	invalidE := invalidGroup(keys, "pe", true)
	invalidA := invalidGroup(keys, "pa", false)
	branches := []string{invalidE, invalidA, strings.Join(missing, ", "), "SELECT 'unexpected', NULL, " + joinedKeys(keys) + ", " + rawKey("j", keys, true) + ", " + rawKey("j", keys, false) + ", NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, CAST(NULL AS VARCHAR[]), list_value(j.actual_row_id) FROM joined j WHERE j.expected_row_id IS NULL"}
	if spec.IncludeMatches {
		branches = append(branches, "SELECT 'match', NULL, "+joinedKeys(keys)+", "+rawKey("j", keys, true)+", "+rawKey("j", keys, false)+", NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, list_value(j.expected_row_id), list_value(j.actual_row_id) FROM joined j WHERE j.expected_row_id IS NOT NULL AND j.actual_row_id IS NOT NULL")
	}
	for i, f := range fields {
		ev, av := "j."+quoteIdent("ef_"+strconv.Itoa(i)), "j."+quoteIdent("af_"+strconv.Itoa(i))
		shownE, shownA := ev, av
		if zone := zonedSides[i]; zone[0] != nil {
			shownE, shownA = zone[0].shown(ev), zone[1].shown(av)
			ev, av = zone[0].utc(ev), zone[1].utc(av)
		}
		if exact[i] {
			// Compare as exact decimals: left to DuckDB, a DOUBLE on either side
			// would round the other and hide the difference.
			ev, av = exactDecimalSQL(ev, floatE[i]), exactDecimalSQL(av, floatA[i])
		}
		result := "CASE WHEN " + ev + " IS NOT DISTINCT FROM " + av + " THEN 'equal' WHEN " + ev + " IS NULL OR " + av + " IS NULL THEN 'different'"
		if numeric[i] {
			left := "abs(CAST(" + av + " AS DECIMAL(38,18)) - CAST(" + ev + " AS DECIMAL(38,18)))"
			tolerancePredicate := left + " <= CAST(" + fmt.Sprintf("%g", f.Absolute) + " AS DECIMAL(38,18))"
			if f.Relative != 0 {
				r := "CAST(" + fmt.Sprintf("%g", f.Relative) + " AS DECIMAL(38,18))"
				tolerancePredicate = left + " <= CAST(" + fmt.Sprintf("%g", f.Absolute) + " AS DECIMAL(38,18)) OR " + left + " <= " + r + " * abs(CAST(" + ev + " AS DECIMAL(38,18))) OR " + left + " <= " + r + " * abs(CAST(" + av + " AS DECIMAL(38,18)))"
			}
			result += " WHEN " + tolerancePredicate + " THEN 'tolerated'"
		}
		result += " ELSE 'different' END"
		delta, tol := "CAST(NULL AS DECIMAL(38,18))", "CAST(NULL AS DECIMAL(38,18))"
		if numeric[i] {
			delta = "CASE WHEN " + ev + " IS NOT NULL AND " + av + " IS NOT NULL THEN CAST(" + av + " AS DECIMAL(38,18))-CAST(" + ev + " AS DECIMAL(38,18)) END"
			a := "CAST(" + fmt.Sprintf("%g", f.Absolute) + " AS DECIMAL(38,18))"
			r := "CAST(" + fmt.Sprintf("%g", f.Relative) + " AS DECIMAL(38,18))"
			tol = "CASE WHEN " + a + " >= " + r + " * abs(CAST(" + ev + " AS DECIMAL(38,18))) AND " + a + " >= " + r + " * abs(CAST(" + av + " AS DECIMAL(38,18))) THEN " + a + " WHEN abs(CAST(" + ev + " AS DECIMAL(38,18))) >= abs(CAST(" + av + " AS DECIMAL(38,18))) THEN " + r + " * abs(CAST(" + ev + " AS DECIMAL(38,18))) ELSE " + r + " * abs(CAST(" + av + " AS DECIMAL(38,18))) END"
		}
		branches = append(branches, "SELECT 'value_discrepancy', "+result+", "+joinedKeys(keys)+", "+rawKey("j", keys, true)+", "+rawKey("j", keys, false)+", "+quoteLiteral(f.Expected)+", "+tagged(shownE, typeName(expectedCols[f.Expected]))+", "+tagged(shownA, typeName(actualCols[f.Actual]))+", "+quoteLiteral(typeName(expectedCols[f.Expected]))+", "+quoteLiteral(typeName(actualCols[f.Actual]))+", "+delta+", "+tol+", NULL, NULL, list_value(j.expected_row_id), list_value(j.actual_row_id) FROM joined j WHERE j.expected_row_id IS NOT NULL AND j.actual_row_id IS NOT NULL AND ("+result+") IN ('tolerated','different')")
	}
	columnNames := []string{"category", "field_result"}
	for _, k := range keys {
		columnNames = append(columnNames, quoteIdent(k.Expected))
	}
	columnNames = append(columnNames, "expected_raw_key", "actual_raw_key", "field", "expected", "actual", "expected_type", "actual_type", "delta", "tolerance", "reason", "row_count", "expected_row_ids", "actual_row_ids")
	orderKeys := make([]string, len(keys))
	for i, k := range keys {
		orderKeys[i] = quoteIdent(k.Expected)
	}
	return "WITH expected AS (" + baseE + "), actual AS (" + baseA + "), expected_profile AS (" + profileE + "), actual_profile AS (" + profileA + "), valid_expected AS (" + validE + "), valid_actual AS (" + validA + "), joined AS (" + joined + ") SELECT * FROM (" + strings.Join(branches, " UNION ALL ") + ") AS findings(" + strings.Join(columnNames, ", ") + ") ORDER BY category, " + strings.Join(orderKeys, ", ") + ", field, expected_row_ids, actual_row_ids", nil
}

func isNumericType(t domain.ColumnType) bool {
	return t == domain.ColumnTypeInteger || t == domain.ColumnTypeFloat
}

// sideType is the type one side of a field is compared as (the column's, or
// whatever its expression yields), its DuckDB type, and whether its values are
// floating point.
func (s *Store) sideType(ds *domain.Dataset, column domain.Column, name, expression string) (domain.ColumnType, string, bool, error) {
	var dbType string
	if err := s.DB().QueryRow("SELECT column_type FROM (DESCRIBE SELECT " + fieldExpression(name, expression) + " FROM " + SnapshotSource(ds.SnapshotPath) + ")").Scan(&dbType); err != nil {
		return "", "", false, err
	}
	floating := dbType == "DOUBLE" || dbType == "FLOAT"
	if expression == "" {
		return column.Type, dbType, floating, nil
	}
	return mapDuckDBType(dbType), dbType, floating, nil
}

// exactDecimalSQL reads one side of an exact comparison. A floating point value
// is already approximate, so it is rounded to 18 places (1.0/300 has more);
// anything else must be readable without rounding.
func exactDecimalSQL(value string, floating bool) string {
	text := "CAST(" + value + " AS VARCHAR)"
	if floating {
		return "CAST(" + text + " AS DECIMAL(38,18))"
	}
	return strictDecimalSQL(text)
}

// strictDecimalSQL reads text as DECIMAL(38,18), failing on anything that is not
// a number or would be rounded. A plain cast rounds past 18 decimal places. The
// guided setup saves the same rule (ui/src/lib/compareParse.ts).
func strictDecimalSQL(text string) string {
	digits := "replace(" + text + ", '_', '')"
	return "CAST(CASE WHEN NOT regexp_full_match(" + digits + `, '\s*[+-]?([0-9]+(\.[0-9]*)?|\.[0-9]+)([eE][+-]?[0-9]+)?\s*')` +
		" OR length(regexp_extract(" + digits + `, '\.([0-9]*?)0*([eE]|\s*$)', 1))` +
		" - coalesce(CAST(nullif(regexp_extract(" + digits + `, '[eE]([+-]?[0-9]+)\s*$', 1), '') AS INTEGER), 0) > 18` +
		" THEN 'not an exact number: ' || " + text + " ELSE " + text + " END AS DECIMAL(38,18))"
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
	if ds.Meta[domain.MetaLineageBrokenBy] != "" {
		return "", fmt.Errorf("compare: %s dataset lost source row identity at %s step", side, ds.Meta[domain.MetaLineageBrokenBy])
	}
	if !ds.HasSourceOrdinal() {
		return "", fmt.Errorf("compare: %s dataset is missing verified source row identity", side)
	}
	return quoteLiteral(side+":") + " || CAST(" + quoteIdent(SourceOrdinalColumn) + " AS VARCHAR)", nil
}

func validateCompareTypes(expected, actual *domain.Dataset, field domain.CompareField, ec, ac domain.Column) error {
	if !compatibleCompareTypes(ec, ac) {
		return fmt.Errorf("compare: field %q has incompatible types %s and %s", field.Expected, typeName(ec), typeName(ac))
	}
	timed := sideHasTime(expected, ec, field.Expected, "", ec.DBType) || sideHasTime(actual, ac, field.Actual, "", ac.DBType)
	if timed && field.Timezone == "" {
		return missingTimezone(field)
	}
	return nil
}

// sideHasTime reports whether one side of a field is a date and time, which
// needs a declared timezone. An expression is judged by the type it yields, a
// plain column also by what the importer read.
func sideHasTime(ds *domain.Dataset, column domain.Column, name, expression, dbType string) bool {
	if expression != "" {
		return strings.Contains(strings.ToUpper(dbType), "TIMESTAMP")
	}
	return ds.Meta[domain.MetaTemporal+name] == "naive" || strings.Contains(strings.ToUpper(column.DBType), "TIMESTAMP")
}

func missingTimezone(field domain.CompareField) error {
	return fmt.Errorf("compare: field %q contains a date and time; set timezone: UTC on the field (times without a zone are compared as UTC), or the IANA zone they were recorded in", field.Expected)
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

// normalizeKey applies a key's cast and text normalization to expr.
func normalizeKey(expr string, key domain.CompareKey) string {
	if key.Cast != "" {
		expr = "CAST(" + expr + " AS " + castTypes[key.Cast] + ")"
	}
	switch key.Normalization {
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
func rawProfile(keys []domain.CompareKey, expected bool) string {
	parts := make([]string, len(keys))
	prefix, rowID := "e", "expected_row_id"
	if !expected {
		prefix, rowID = "a", "actual_row_id"
	}
	for i := range keys {
		parts[i] = "list(" + quoteIdent(prefix+"_raw_k"+strconv.Itoa(i)) + " ORDER BY " + quoteIdent(rowID) + ")[1] AS " + quoteIdent(prefix+"_raw_k"+strconv.Itoa(i))
	}
	return strings.Join(parts, ", ")
}

func rawKeyProfile(alias string, keys []domain.CompareKey, expected bool) string {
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

func rawKey(alias string, keys []domain.CompareKey, expected bool) string {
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

// joinedKeys selects the joined relation's normalized key columns.
func joinedKeys(keys []domain.CompareKey) string {
	out := make([]string, len(keys))
	for i := range keys {
		n := strconv.Itoa(i)
		out[i] = "COALESCE(j.key_" + n + ", j.actual_key_" + n + ")"
	}
	return strings.Join(out, ", ")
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

func invalidGroup(keys []domain.CompareKey, alias string, expected bool) string {
	parts := make([]string, len(keys))
	for i := range keys {
		parts[i] = alias + "." + quoteIdent(keyAliasSide(expected, i))
	}
	out := []string{"SELECT 'duplicate_key' AS category", "NULL AS field_result"}
	for i, k := range keys {
		out = append(out, parts[i]+" AS "+quoteIdent(k.Expected))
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

func validRows(source string, keys []domain.CompareKey, alias string, expected bool) string {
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
