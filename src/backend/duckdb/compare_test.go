package duckdb

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"datamancer/src/backend/domain"
)

// compareRelationOf parses spec as the engine does, then compiles it.
func (s *Store) compareRelationOf(t *testing.T, expected, actual *domain.Dataset, spec domain.TransformSpec) (string, error) {
	t.Helper()
	compare, err := domain.ParseCompareSpec(spec.Params)
	if err != nil {
		return "", err
	}
	return s.CompareRelation(expected, actual, compare)
}

func (s *Store) compareSummaryOf(t *testing.T, expected, actual *domain.Dataset, spec domain.TransformSpec) (domain.CompareSummary, error) {
	t.Helper()
	compare, err := domain.ParseCompareSpec(spec.Params)
	if err != nil {
		return domain.CompareSummary{}, err
	}
	return s.CompareSummary(t.Context(), expected, actual, compare)
}

func compareSnapshotOf(t *testing.T, s *Store, name, query string) *domain.Dataset {
	t.Helper()
	base := snapshotOf(t, s, name, query)
	lineageName := name + "_lineage"
	if err := s.ExecSQL(t.Context(), "CREATE TABLE "+quoteIdent(lineageName)+" AS SELECT *, row_number() OVER () - 1 AS "+quoteIdent(SourceOrdinalColumn)+" FROM "+SnapshotSource(base.SnapshotPath)); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), lineageName+".parquet")
	if err := s.SnapshotParquet(t.Context(), lineageName, path); err != nil {
		t.Fatal(err)
	}
	base.SnapshotPath = path
	base.Meta = map[string]string{"sourceOrdinal": "true"}
	return base
}

func TestCompareSourceRowIDUsesImmutableOrdinal(t *testing.T) {
	query, err := (*Store)(nil).compareRelationOf(t,
		&domain.Dataset{ID: "expected", Meta: map[string]string{"sourceOrdinal": "true"}, SnapshotPath: "expected.parquet", Columns: []domain.Column{{Name: "id"}, {Name: "value"}}},
		&domain.Dataset{ID: "actual", Meta: map[string]string{"sourceOrdinal": "true"}, SnapshotPath: "actual.parquet", Columns: []domain.Column{{Name: "id"}, {Name: "value"}}},
		domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{"keys": []any{map[string]any{"expected": "id", "actual": "id"}}, "fields": []any{map[string]any{"expected": "value", "actual": "value"}}}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(query, `"__datamancer_source_ordinal"`) || strings.Contains(query, "row_number() OVER () - 1 AS expected_row_id") {
		t.Fatalf("compare did not use persisted source ordinal: %s", query)
	}
}

func TestCompareReportsLineageBreakingStep(t *testing.T) {
	spec := domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{
		"keys":   []any{map[string]any{"expected": "id", "actual": "id"}},
		"fields": []any{map[string]any{"expected": "value", "actual": "value"}},
	}}
	_, err := (*Store)(nil).compareRelationOf(t,
		&domain.Dataset{SnapshotPath: "expected.parquet", Meta: map[string]string{"sourceOrdinal": "true"}, Columns: []domain.Column{{Name: "id"}, {Name: "value"}}},
		&domain.Dataset{SnapshotPath: "sql.parquet", Meta: map[string]string{"lineageBrokenBy": "sql"}, Columns: []domain.Column{{Name: "id"}, {Name: "value"}}}, spec)
	if err == nil || !strings.Contains(err.Error(), "sql step") {
		t.Fatalf("lineage-breaking SQL accepted without explicit error: %v", err)
	}
}

func TestCompareRejectsMissingSourceLineage(t *testing.T) {
	spec := domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{
		"keys":   []any{map[string]any{"expected": "id", "actual": "id"}},
		"fields": []any{map[string]any{"expected": "value", "actual": "value"}},
	}}
	_, err := (*Store)(nil).compareRelationOf(t,
		&domain.Dataset{SnapshotPath: "expected.parquet", Columns: []domain.Column{{Name: "id"}, {Name: "value"}}},
		&domain.Dataset{SnapshotPath: "actual.parquet", Meta: map[string]string{"sourceOrdinal": "true"}, Columns: []domain.Column{{Name: "id"}, {Name: "value"}}}, spec)
	if err == nil || !strings.Contains(err.Error(), "missing verified source row identity") {
		t.Fatalf("missing lineage accepted: %v", err)
	}
}

func TestCompareRejectsDuplicateActualFieldsAndInvalidTolerance(t *testing.T) {
	base := func(fields []any) domain.TransformSpec {
		return domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{"keys": []any{map[string]any{"expected": "id", "actual": "id"}}, "fields": fields}}
	}
	ds := func() *domain.Dataset {
		return &domain.Dataset{SnapshotPath: "x", Meta: map[string]string{"sourceOrdinal": "true"}, Columns: []domain.Column{{Name: "id"}, {Name: "value"}, {Name: "other"}}}
	}
	if _, err := (*Store)(nil).compareRelationOf(t, ds(), ds(), base([]any{map[string]any{"expected": "value", "actual": "value"}, map[string]any{"expected": "other", "actual": "value"}})); err == nil || !strings.Contains(err.Error(), "actual field") {
		t.Fatalf("duplicate actual field accepted: %v", err)
	}
	if _, err := (*Store)(nil).compareRelationOf(t, ds(), ds(), base([]any{map[string]any{"expected": "value", "actual": "value", "absolute": "0.1"}})); err == nil || !strings.Contains(err.Error(), "tolerance") {
		t.Fatalf("invalid tolerance accepted: %v", err)
	}
}

func TestCompareRejectsUnsafeKeyCast(t *testing.T) {
	spec := domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{"keys": []any{map[string]any{"expected": "id", "actual": "id", "cast": "VARCHAR) FROM read_parquet('evil') --"}}, "fields": []any{map[string]any{"expected": "value", "actual": "value"}}}}
	_, err := (*Store)(nil).compareRelationOf(t, &domain.Dataset{SnapshotPath: "e", Meta: map[string]string{"sourceOrdinal": "true"}, Columns: []domain.Column{{Name: "id"}, {Name: "value"}}}, &domain.Dataset{SnapshotPath: "a", Meta: map[string]string{"sourceOrdinal": "true"}, Columns: []domain.Column{{Name: "id"}, {Name: "value"}}}, spec)
	if err == nil || !strings.Contains(err.Error(), "cast") {
		t.Fatalf("unsafe cast accepted: %v", err)
	}
}

func TestCompareSQLQuotesIdentifiersAndKeepsDirection(t *testing.T) {
	store := (*Store)(nil)
	query, err := store.compareRelationOf(t, &domain.Dataset{SnapshotPath: "expected.parquet", Meta: map[string]string{"sourceOrdinal": "true"}, Columns: []domain.Column{{Name: "customer_id"}, {Name: "balance"}}}, &domain.Dataset{SnapshotPath: "actual.parquet", Meta: map[string]string{"sourceOrdinal": "true"}, Columns: []domain.Column{{Name: "external_id"}, {Name: "balance"}}}, domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{"keys": []any{map[string]any{"expected": "customer_id", "actual": "external_id"}}, "fields": []any{map[string]any{"expected": "balance", "actual": "balance", "absolute": 0.01}}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"FULL OUTER JOIN", "value_discrepancy", "expected_row_id", "actual_row_id", `read_parquet('expected.parquet')`} {
		if !strings.Contains(query, part) {
			t.Errorf("query missing %q: %s", part, query)
		}
	}
	if strings.Contains(query, "read_parquet('actual.parquet') FROM expected") {
		t.Fatal("expected/reference direction was reversed")
	}
}

func TestCompareSummaryIsIndependentOfMatchRows(t *testing.T) {
	s := openTestStore(t)
	expected := compareSnapshotOf(t, s, "summary_expected", `SELECT * FROM (VALUES (1, 'same'), (2, 'near'), (3, 'missing')) v(id, value)`)
	actual := compareSnapshotOf(t, s, "summary_actual", `SELECT * FROM (VALUES (1, 'same'), (2, 'changed'), (4, 'extra')) v(id, value)`)
	spec := domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{"keys": []any{map[string]any{"expected": "id", "actual": "id"}}, "fields": []any{map[string]any{"expected": "value", "actual": "value"}}}}
	without, err := s.compareSummaryOf(t, expected, actual, spec)
	if err != nil {
		t.Fatal(err)
	}
	spec.Params["include_matches"] = true
	with, err := s.compareSummaryOf(t, expected, actual, spec)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%+v", without) != fmt.Sprintf("%+v", with) {
		t.Fatalf("summary changed with include_matches: %+v vs %+v", without, with)
	}
	if without.Matched != 2 || without.Discrepant != 1 || without.Missing != 1 || without.Unexpected != 1 {
		t.Fatalf("summary counts = %+v", without)
	}
}

func TestCompareSummaryListsOneSidedColumns(t *testing.T) {
	s := openTestStore(t)
	expected := compareSnapshotOf(t, s, "onesided_expected", `SELECT * FROM (VALUES (1, 'e', 'only-e')) v(id, value, expected_only)`)
	actual := compareSnapshotOf(t, s, "onesided_actual", `SELECT * FROM (VALUES (1, 'a', 'only-a')) v(id, value, actual_only)`)
	summary, err := s.compareSummaryOf(t, expected, actual, domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{"keys": []any{map[string]any{"expected": "id", "actual": "id"}}, "fields": []any{map[string]any{"expected": "value", "actual": "value"}}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(summary.OneSidedColumns) != 2 {
		t.Fatalf("one-sided columns = %+v", summary.OneSidedColumns)
	}
	if summary.OneSidedColumns[0].Name != "actual_only" || summary.OneSidedColumns[0].Side != "actual" || summary.OneSidedColumns[1].Name != "expected_only" || summary.OneSidedColumns[1].Side != "expected" {
		t.Fatalf("one-sided columns = %+v", summary.OneSidedColumns)
	}
}

func TestCompareRejectsIncompatibleAndNaiveTemporalTypes(t *testing.T) {
	expected := &domain.Dataset{SnapshotPath: "e", Columns: []domain.Column{{Name: "id", Type: domain.ColumnTypeInteger}, {Name: "value", Type: domain.ColumnTypeFloat}}}
	actual := &domain.Dataset{SnapshotPath: "a", Columns: []domain.Column{{Name: "id", Type: domain.ColumnTypeInteger}, {Name: "value", Type: domain.ColumnTypeString}}}
	spec := domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{"keys": []any{map[string]any{"expected": "id", "actual": "id"}}, "fields": []any{map[string]any{"expected": "value", "actual": "value"}}}}
	if _, err := (*Store)(nil).compareRelationOf(t, expected, actual, spec); err == nil || !strings.Contains(err.Error(), "value") || !strings.Contains(err.Error(), "float") || !strings.Contains(err.Error(), "string") {
		t.Fatalf("type error = %v", err)
	}
	expected = &domain.Dataset{SnapshotPath: "e", Meta: map[string]string{"temporal:when": "naive", "sourceOrdinal": "true"}, Columns: []domain.Column{{Name: "id", Type: domain.ColumnTypeInteger}, {Name: "when", Type: domain.ColumnTypeDate, DBType: "TIMESTAMP"}}}
	actual = &domain.Dataset{SnapshotPath: "a", Meta: map[string]string{"temporal:when": "naive", "sourceOrdinal": "true"}, Columns: []domain.Column{{Name: "id", Type: domain.ColumnTypeInteger}, {Name: "when", Type: domain.ColumnTypeDate, DBType: "TIMESTAMP"}}}
	spec.Params["fields"] = []any{map[string]any{"expected": "when", "actual": "when"}}
	if _, err := (*Store)(nil).compareRelationOf(t, expected, actual, spec); err == nil || !strings.Contains(err.Error(), "timezone") {
		t.Fatalf("temporal error = %v", err)
	}
	spec.Params["fields"] = []any{map[string]any{"expected": "when", "actual": "when", "timezone": "UTC"}}
	if _, err := (*Store)(nil).compareRelationOf(t, expected, actual, spec); err != nil {
		t.Fatalf("declared timezone rejected: %v", err)
	}
}

func TestCompareTypedNullAndEmptyString(t *testing.T) {
	s := openTestStore(t)
	expected := compareSnapshotOf(t, s, "typed_null_expected", `SELECT * FROM (VALUES (1, CAST(NULL AS VARCHAR)), (2, CAST(NULL AS VARCHAR))) v(id, value)`)
	actual := compareSnapshotOf(t, s, "typed_null_actual", `SELECT * FROM (VALUES (1, CAST(NULL AS VARCHAR)), (2, '')) v(id, value)`)
	spec := domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{
		"keys":   []any{map[string]any{"expected": "id", "actual": "id"}},
		"fields": []any{map[string]any{"expected": "value", "actual": "value"}},
	}}
	query, err := s.compareRelationOf(t, expected, actual, spec)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CreateViewAs(t.Context(), "typed_null_result", query); err != nil {
		t.Fatal(err)
	}
	var findings int
	if err := s.DB().QueryRowContext(t.Context(), `SELECT count(*) FROM typed_null_result`).Scan(&findings); err != nil {
		t.Fatal(err)
	}
	if findings != 1 {
		t.Fatalf("null comparison findings = %d, want only null/empty discrepancy", findings)
	}
	var category, result string
	if err := s.DB().QueryRowContext(t.Context(), `SELECT category, field_result FROM typed_null_result`).Scan(&category, &result); err != nil {
		t.Fatal(err)
	}
	if category != "value_discrepancy" || result != "different" {
		t.Fatalf("null/empty finding = %s/%s", category, result)
	}
}

func TestCompareExactDecimals(t *testing.T) {
	s := openTestStore(t)
	expected := compareSnapshotOf(t, s, "exact_decimal_expected", `SELECT * FROM (VALUES (1, CAST('10.10' AS DECIMAL(20,2))), (2, CAST('12345678901234.56' AS DECIMAL(20,2)))) v(id, amount)`)
	actual := compareSnapshotOf(t, s, "exact_decimal_actual", `SELECT * FROM (VALUES (1, CAST('10.1' AS DECIMAL(20,1))), (2, CAST('12345678901234.57' AS DECIMAL(20,2)))) v(id, amount)`)
	spec := domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{
		"keys":   []any{map[string]any{"expected": "id", "actual": "id"}},
		"fields": []any{map[string]any{"expected": "amount", "actual": "amount"}},
	}}
	query, err := s.compareRelationOf(t, expected, actual, spec)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CreateViewAs(t.Context(), "exact_decimal_result", query); err != nil {
		t.Fatal(err)
	}
	var findings, exactDelta int
	if err := s.DB().QueryRowContext(t.Context(), `SELECT count(*), count(*) FILTER (WHERE delta = CAST('0.01' AS DECIMAL(38,18))) FROM exact_decimal_result`).Scan(&findings, &exactDelta); err != nil {
		t.Fatal(err)
	}
	if findings != 1 || exactDelta != 1 {
		t.Fatalf("decimal findings=%d exact_delta=%d, want one exact 0.01 discrepancy", findings, exactDelta)
	}
}

func TestCompareIDsStayText(t *testing.T) {
	s := openTestStore(t)
	expected := compareSnapshotOf(t, s, "text_id_expected", `SELECT * FROM (VALUES ('007', 'same')) v(id, value)`)
	actual := compareSnapshotOf(t, s, "text_id_actual", `SELECT * FROM (VALUES ('7', 'same')) v(id, value)`)
	spec := domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{
		"keys":   []any{map[string]any{"expected": "id", "actual": "id"}},
		"fields": []any{map[string]any{"expected": "value", "actual": "value"}},
	}}
	query, err := s.compareRelationOf(t, expected, actual, spec)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CreateViewAs(t.Context(), "text_id_result", query); err != nil {
		t.Fatal(err)
	}
	var missing, unexpected int
	if err := s.DB().QueryRowContext(t.Context(), `SELECT count(*) FILTER (WHERE category = 'missing'), count(*) FILTER (WHERE category = 'unexpected') FROM text_id_result`).Scan(&missing, &unexpected); err != nil {
		t.Fatal(err)
	}
	if missing != 1 || unexpected != 1 {
		t.Fatalf("text ID classification = missing:%d unexpected:%d, want one of each", missing, unexpected)
	}
}

func TestCompareCalendarDates(t *testing.T) {
	s := openTestStore(t)
	expected := compareSnapshotOf(t, s, "calendar_date_expected", `SELECT * FROM (VALUES (1, DATE '2024-01-01'), (2, DATE '2024-01-02')) v(id, day)`)
	actual := compareSnapshotOf(t, s, "calendar_date_actual", `SELECT * FROM (VALUES (1, DATE '2024-01-01'), (2, DATE '2024-01-03')) v(id, day)`)
	spec := domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{
		"keys":   []any{map[string]any{"expected": "id", "actual": "id"}},
		"fields": []any{map[string]any{"expected": "day", "actual": "day"}},
	}}
	query, err := s.compareRelationOf(t, expected, actual, spec)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CreateViewAs(t.Context(), "calendar_date_result", query); err != nil {
		t.Fatal(err)
	}
	var findings int
	if err := s.DB().QueryRowContext(t.Context(), `SELECT count(*) FROM calendar_date_result`).Scan(&findings); err != nil {
		t.Fatal(err)
	}
	if findings != 1 {
		t.Fatalf("calendar date findings = %d, want one different day", findings)
	}
}

func TestCompareCompositeKeyNormalization(t *testing.T) {
	s := openTestStore(t)
	expected := compareSnapshotOf(t, s, "compare_expected", `SELECT * FROM (VALUES (1, 'US', 10.0)) v(id, region, amount)`)
	actual := compareSnapshotOf(t, s, "compare_actual", `SELECT * FROM (VALUES (' 1 ', 'us', 10.4)) v(id, region, amount)`)
	spec := domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{
		"keys": []any{
			map[string]any{"expected": "id", "actual": "id", "normalization": "trim"},
			map[string]any{"expected": "region", "actual": "region", "normalization": "lowercase"},
		},
		"fields": []any{map[string]any{"expected": "amount", "actual": "amount", "absolute": 0.5}},
	}}
	query, err := s.compareRelationOf(t, expected, actual, spec)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CreateViewAs(t.Context(), "compare_result", query); err != nil {
		t.Fatalf("compare query: %v\n%s", err, query)
	}
	var category, result string
	if err := s.DB().QueryRowContext(t.Context(), `SELECT category, field_result FROM compare_result`).Scan(&category, &result); err != nil {
		t.Fatal(err)
	}
	if category != "value_discrepancy" || result != "tolerated" {
		t.Fatalf("finding = %s/%s", category, result)
	}
	var normalizedID, normalizedRegion string
	if err := s.DB().QueryRowContext(t.Context(), `SELECT id, region FROM compare_result`).Scan(&normalizedID, &normalizedRegion); err != nil {
		t.Fatal(err)
	}
	if normalizedID != "1" || normalizedRegion != "us" {
		t.Fatalf("normalized keys = %q/%q", normalizedID, normalizedRegion)
	}
	columns, err := s.DescribeTable(t.Context(), "compare_result")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"category", "field_result", "id", "region", "expected_raw_key", "actual_raw_key", "field", "expected", "actual", "expected_type", "actual_type", "delta", "tolerance", "reason", "row_count", "expected_row_ids", "actual_row_ids"}
	for i, name := range want {
		if i >= len(columns) || columns[i].Name != name {
			t.Fatalf("column %d = %v, want %q", i, columns, name)
		}
	}
}

func TestCompareDuplicateGroupsAreSingleFindings(t *testing.T) {
	s := openTestStore(t)
	expected := compareSnapshotOf(t, s, "duplicate_expected", `SELECT * FROM (VALUES (1, 'a'), (1, 'b')) v(id, value)`)
	actual := compareSnapshotOf(t, s, "duplicate_actual", `SELECT * FROM (VALUES (1, 'a'), (1, 'b')) v(id, value)`)
	spec := domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{"keys": []any{map[string]any{"expected": "id", "actual": "id"}}, "fields": []any{map[string]any{"expected": "value", "actual": "value"}}}}
	query, err := s.compareRelationOf(t, expected, actual, spec)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CreateViewAs(t.Context(), "duplicate_result", query); err != nil {
		t.Fatal(err)
	}
	rows, err := s.DB().QueryContext(t.Context(), `SELECT category, reason, row_count, CAST(expected_row_ids AS VARCHAR), CAST(actual_row_ids AS VARCHAR) FROM duplicate_result`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	seen := 0
	for rows.Next() {
		var category, reason string
		var expectedIDs, actualIDs sql.NullString
		var count int64
		if err := rows.Scan(&category, &reason, &count, &expectedIDs, &actualIDs); err != nil {
			t.Fatal(err)
		}
		if category != "duplicate_key" || reason != "duplicate" || count != 2 {
			t.Fatalf("duplicate finding = %q %q %d", category, reason, count)
		}
		if (expectedIDs.Valid && expectedIDs.String == "[]") || (actualIDs.Valid && actualIDs.String == "[]") {
			t.Fatalf("missing source IDs: %q/%q", expectedIDs.String, actualIDs.String)
		}
		seen++
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if seen != 2 {
		t.Fatalf("duplicate findings = %d, want one per side", seen)
	}
}

func TestCompareRelativeToleranceBoundary(t *testing.T) {
	s := openTestStore(t)
	expected := compareSnapshotOf(t, s, "relative_expected", `SELECT * FROM (VALUES (1, 100.0)) v(id, amount)`)
	for _, tc := range []struct {
		name   string
		actual float64
		want   string
	}{{"boundary", 110, "tolerated"}, {"outside", 111.2, "different"}} {
		actual := compareSnapshotOf(t, s, "relative_actual_"+tc.name, fmt.Sprintf(`SELECT * FROM (VALUES (1, %g)) v(id, amount)`, tc.actual))
		query, err := s.compareRelationOf(t, expected, actual, domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{"keys": []any{map[string]any{"expected": "id", "actual": "id"}}, "fields": []any{map[string]any{"expected": "amount", "actual": "amount", "relative": 0.1}}}})
		if err != nil {
			t.Fatal(err)
		}
		view := "relative_result_" + tc.name
		if err := s.CreateViewAs(t.Context(), view, query); err != nil {
			t.Fatal(err)
		}
		var got string
		if err := s.DB().QueryRowContext(t.Context(), "SELECT field_result FROM "+quoteIdent(view)).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != tc.want {
			t.Fatalf("%s result = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestCompareIncludeMatchesIsAnOutputOnlyOption(t *testing.T) {
	base := domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{"keys": []any{map[string]any{"expected": "id", "actual": "id"}}, "fields": []any{map[string]any{"expected": "value", "actual": "value"}}}}
	without, err := (*Store)(nil).compareRelationOf(t, &domain.Dataset{SnapshotPath: "e", Meta: map[string]string{"sourceOrdinal": "true"}, Columns: []domain.Column{{Name: "id"}, {Name: "value"}}}, &domain.Dataset{SnapshotPath: "a", Meta: map[string]string{"sourceOrdinal": "true"}, Columns: []domain.Column{{Name: "id"}, {Name: "value"}}}, base)
	if err != nil {
		t.Fatal(err)
	}
	base.Params["include_matches"] = true
	with, err := (*Store)(nil).compareRelationOf(t, &domain.Dataset{SnapshotPath: "e", Meta: map[string]string{"sourceOrdinal": "true"}, Columns: []domain.Column{{Name: "id"}, {Name: "value"}}}, &domain.Dataset{SnapshotPath: "a", Meta: map[string]string{"sourceOrdinal": "true"}, Columns: []domain.Column{{Name: "id"}, {Name: "value"}}}, base)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(without, "SELECT 'match'") || !strings.Contains(with, "SELECT 'match'") {
		t.Fatal("include_matches did not only control match rows")
	}
}

func TestEveryPortableCastTypeHasASQLType(t *testing.T) {
	if len(castTypes) != len(domain.CastTypes) {
		t.Fatalf("castTypes = %v, domain.CastTypes = %v", castTypes, domain.CastTypes)
	}
	for _, name := range domain.CastTypes {
		if castTypes[name] == "" {
			t.Errorf("cast type %q has no SQL type", name)
		}
	}
}

func TestCompareTimezoneAcceptsOnlyKnownZones(t *testing.T) {
	spec := func(zone string) map[string]any {
		return map[string]any{
			"keys":   []any{map[string]any{"expected": "id", "actual": "id"}},
			"fields": []any{map[string]any{"expected": "v", "actual": "v", "timezone": zone}},
		}
	}
	for _, zone := range []string{"", "UTC", "utc", "Europe/Berlin", "Australia/Sydney", "Etc/UTC"} {
		if _, err := domain.ParseCompareSpec(spec(zone)); err != nil {
			t.Errorf("timezone %q refused: %v", zone, err)
		}
	}
	for _, zone := range []string{"Z", "+00:00", "Local", "Not/AZone", " UTC"} {
		if _, err := domain.ParseCompareSpec(spec(zone)); !errors.Is(err, domain.ErrCompareTimezone) || !strings.Contains(err.Error(), "fields[0]") {
			t.Errorf("timezone %q: %v", zone, err)
		}
	}
}

func TestCompareExpressionTimesNeedTimezone(t *testing.T) {
	s := openTestStore(t)
	expected := compareSnapshotOf(t, s, "tz_expected", `SELECT 1 AS id, '2025-03-30 02:30' AS raw, TIMESTAMP '2025-03-30 02:30' AS at`)
	actual := compareSnapshotOf(t, s, "tz_actual", `SELECT 1 AS id, '2025-03-30 04:30+0200' AS raw, TIMESTAMP '2025-03-30 02:30' AS at`)
	local := "strptime(raw, '%Y-%m-%d %H:%M')"
	zoned := "strptime(raw, '%Y-%m-%d %H:%M%z')"
	for name, field := range map[string]map[string]any{
		"both expressions":     {"expected": "raw", "actual": "raw", "expected_expression": local, "actual_expression": zoned},
		"one expression":       {"expected": "at", "actual": "raw", "actual_expression": zoned},
		"column in expression": {"expected": "at", "actual": "at", "expected_expression": "at"},
		"date against a time":  {"expected": "raw", "actual": "at", "expected_expression": "CAST(" + local + " AS DATE)"},
	} {
		spec := domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{
			"keys":   []any{map[string]any{"expected": "id", "actual": "id"}},
			"fields": []any{field},
		}}
		if _, err := s.compareRelationOf(t, expected, actual, spec); err == nil || !strings.Contains(err.Error(), "timezone") {
			t.Errorf("%s without timezone: %v", name, err)
		}
		field["timezone"] = "UTC"
		if _, err := s.compareRelationOf(t, expected, actual, spec); err != nil {
			t.Errorf("%s with UTC: %v", name, err)
		}
	}

	// Times without a zone are UTC, including inside another zone's DST gap:
	// 02:30 is the same instant as 04:30+02:00.
	spec := domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{
		"keys":   []any{map[string]any{"expected": "id", "actual": "id"}},
		"fields": []any{map[string]any{"expected": "raw", "actual": "raw", "expected_expression": local, "actual_expression": zoned, "timezone": "UTC"}},
	}}
	summary, err := s.compareSummaryOf(t, expected, actual, spec)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Discrepant != 0 {
		t.Errorf("discrepant = %d, want 0", summary.Discrepant)
	}

	// Dates need no timezone.
	spec.Params["fields"] = []any{map[string]any{"expected": "raw", "actual": "raw", "expected_expression": "CAST(" + local + " AS DATE)", "actual_expression": "CAST(" + zoned + " AS DATE)"}}
	if _, err := s.compareRelationOf(t, expected, actual, spec); err != nil {
		t.Errorf("date expressions: %v", err)
	}
}
