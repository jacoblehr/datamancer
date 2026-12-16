package duckdb

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"datamancer/src/backend/domain"
)

func TestCompareSourceRowIDUsesImmutableOrdinal(t *testing.T) {
	query, err := (*Store)(nil).CompareRelation(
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

func TestCompareSQLQuotesIdentifiersAndKeepsDirection(t *testing.T) {
	store := (*Store)(nil)
	query, err := store.CompareRelation(&domain.Dataset{SnapshotPath: "expected.parquet", Columns: []domain.Column{{Name: "customer_id"}, {Name: "balance"}}}, &domain.Dataset{SnapshotPath: "actual.parquet", Columns: []domain.Column{{Name: "external_id"}, {Name: "balance"}}}, domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{"keys": []any{map[string]any{"expected": "customer_id", "actual": "external_id"}}, "fields": []any{map[string]any{"expected": "balance", "actual": "balance", "absolute": 0.01}}}})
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

func TestCompareCompositeKeyNormalization(t *testing.T) {
	s := openTestStore(t)
	expected := snapshotOf(t, s, "compare_expected", `SELECT * FROM (VALUES (1, 'US', 10.0)) v(id, region, amount)`)
	actual := snapshotOf(t, s, "compare_actual", `SELECT * FROM (VALUES (' 1 ', 'us', 10.4)) v(id, region, amount)`)
	spec := domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{
		"keys": []any{
			map[string]any{"expected": "id", "actual": "id", "normalization": "trim"},
			map[string]any{"expected": "region", "actual": "region", "normalization": "lowercase"},
		},
		"fields": []any{map[string]any{"expected": "amount", "actual": "amount", "absolute": 0.5}},
	}}
	query, err := s.CompareRelation(expected, actual, spec)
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
	want := []string{"category", "field_result", "id", "region", "field", "expected", "actual", "expected_type", "actual_type", "delta", "tolerance", "reason", "row_count", "expected_row_ids", "actual_row_ids"}
	for i, name := range want {
		if i >= len(columns) || columns[i].Name != name {
			t.Fatalf("column %d = %v, want %q", i, columns, name)
		}
	}
}

func TestCompareDuplicateGroupsAreSingleFindings(t *testing.T) {
	s := openTestStore(t)
	expected := snapshotOf(t, s, "duplicate_expected", `SELECT * FROM (VALUES (1, 'a'), (1, 'b')) v(id, value)`)
	actual := snapshotOf(t, s, "duplicate_actual", `SELECT * FROM (VALUES (1, 'a'), (1, 'b')) v(id, value)`)
	spec := domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{"keys": []any{map[string]any{"expected": "id", "actual": "id"}}, "fields": []any{map[string]any{"expected": "value", "actual": "value"}}}}
	query, err := s.CompareRelation(expected, actual, spec)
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
	expected := snapshotOf(t, s, "relative_expected", `SELECT * FROM (VALUES (1, 100.0)) v(id, amount)`)
	for _, tc := range []struct {
		name   string
		actual float64
		want   string
	}{{"boundary", 110, "tolerated"}, {"outside", 111.2, "different"}} {
		actual := snapshotOf(t, s, "relative_actual_"+tc.name, fmt.Sprintf(`SELECT * FROM (VALUES (1, %g)) v(id, amount)`, tc.actual))
		query, err := s.CompareRelation(expected, actual, domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{"keys": []any{map[string]any{"expected": "id", "actual": "id"}}, "fields": []any{map[string]any{"expected": "amount", "actual": "amount", "relative": 0.1}}}})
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
	without, err := (*Store)(nil).CompareRelation(&domain.Dataset{SnapshotPath: "e", Columns: []domain.Column{{Name: "id"}, {Name: "value"}}}, &domain.Dataset{SnapshotPath: "a", Columns: []domain.Column{{Name: "id"}, {Name: "value"}}}, base)
	if err != nil {
		t.Fatal(err)
	}
	base.Params["include_matches"] = true
	with, err := (*Store)(nil).CompareRelation(&domain.Dataset{SnapshotPath: "e", Columns: []domain.Column{{Name: "id"}, {Name: "value"}}}, &domain.Dataset{SnapshotPath: "a", Columns: []domain.Column{{Name: "id"}, {Name: "value"}}}, base)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(without, "SELECT 'match'") || !strings.Contains(with, "SELECT 'match'") {
		t.Fatal("include_matches did not only control match rows")
	}
}
