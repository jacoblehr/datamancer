package duckdb

import (
	"testing"

	"datamancer/src/backend/domain"
)

func TestCompareRawKeyAndFindingsQueryPersisted(t *testing.T) {
	s := openTestStore(t)
	expected := compareSnapshotOf(t, s, "raw_expected", `SELECT * FROM (VALUES (1, 'US', 10.00), (2, 'CA', 20.00)) v(id, region, amount)`)
	actual := compareSnapshotOf(t, s, "raw_actual", `SELECT * FROM (VALUES (' 1 ', 'us', 10.25), ('3', 'MX', 30.00)) v(id, region, amount)`)
	spec := domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{
		"keys":   []any{map[string]any{"expected": "id", "actual": "id", "normalization": "trim"}, map[string]any{"expected": "region", "actual": "region", "normalization": "lowercase"}},
		"fields": []any{map[string]any{"expected": "amount", "actual": "amount"}},
	}}
	query, err := s.compareRelationOf(t, expected, actual, spec)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CreateViewAs(t.Context(), "raw_findings", query); err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/findings.parquet"
	if err := s.SnapshotParquet(t.Context(), "raw_findings", path); err != nil {
		t.Fatal(err)
	}
	page, err := s.QueryFindingsPage(t.Context(), path, FindingsQuery{Category: "value_discrepancy", Limit: 10}, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Rows) != 1 {
		t.Fatalf("page total/rows = %d/%d", page.Total, len(page.Rows))
	}
	if got := page.Rows[0]["expected_raw_key"]; got != `["1","US"]` {
		t.Fatalf("expected raw key = %#v", got)
	}
	if got := page.Rows[0]["actual_raw_key"]; got != `[" 1 ","us"]` {
		t.Fatalf("actual raw key = %#v", got)
	}
	if page.Rows[0]["delta"] == nil || page.Rows[0]["tolerance"] == nil {
		t.Fatalf("typed evidence missing: %#v", page.Rows[0])
	}
}

func TestFindingsQueryRejectsPartialCompositeKey(t *testing.T) {
	s := openTestStore(t)
	path := snapshotOf(t, s, "partial_key", `SELECT 'value_discrepancy' category, 'different' field_result, 'a' id, 'us' region, NULL expected_raw_key, NULL actual_raw_key, 'amount' field`).SnapshotPath
	_, err := s.QueryFindingsPage(t.Context(), path, FindingsQuery{Key: map[string]string{"id": "a"}}, 1<<20)
	if err == nil {
		t.Fatal("partial composite key accepted")
	}
}

func TestCompareWithNullCompositeKeyPublishesMeaningfulRawEvidence(t *testing.T) {
	s := openTestStore(t)
	expected := compareSnapshotOf(t, s, "null_expected", `SELECT CAST(NULL AS VARCHAR) AS id, 'US' AS region, 10.00 AS amount`)
	actual := compareSnapshotOf(t, s, "null_actual", `SELECT CAST(NULL AS VARCHAR) AS id, 'us' AS region, 10.25 AS amount`)
	spec := domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{
		"keys":   []any{map[string]any{"expected": "id", "actual": "id"}, map[string]any{"expected": "region", "actual": "region", "normalization": "lowercase"}},
		"fields": []any{map[string]any{"expected": "amount", "actual": "amount"}},
	}}
	relation, err := s.compareRelationOf(t, expected, actual, spec)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CreateViewAs(t.Context(), "null_findings", relation); err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/null-findings.parquet"
	if err := s.SnapshotParquet(t.Context(), "null_findings", path); err != nil {
		t.Fatal(err)
	}
	page, err := s.QueryFindingsPage(t.Context(), path, FindingsQuery{Limit: 10}, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 || len(page.Rows) != 2 {
		t.Fatalf("null-key findings were not preserved: %+v", page)
	}
	if page.Rows[0]["category"] != "duplicate_key" || page.Rows[0]["expected_raw_key"] != `[null,"US"]` || page.Rows[1]["actual_raw_key"] != `[null,"us"]` {
		t.Fatalf("null-key raw evidence was not preserved: %+v", page.Rows)
	}
}
