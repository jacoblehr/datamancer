package duckdb

import (
	"datamancer/src/backend/domain"
	"strings"
	"testing"
)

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
