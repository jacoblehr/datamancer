package duckdb

import (
	"errors"
	"testing"
)

func persistedFindingsFixture(t *testing.T) (string, *Store) {
	t.Helper()
	s := openTestStore(t)
	if err := s.ExecSQL(t.Context(), `CREATE TABLE findings_edges AS SELECT * FROM (VALUES
		('value_discrepancy','different','1','US','["1","US"]','["1","us"]','amount','decimal:10.00','decimal:10.25',CAST(0.25 AS DECIMAL(38,18)),CAST(0.00 AS DECIMAL(38,18)),['expected:0'],['actual:0']),
		('value_discrepancy','different','2','CA','["2","CA"]','["2","ca"]','amount','decimal:20.00','decimal:20.50',CAST(0.50 AS DECIMAL(38,18)),CAST(0.00 AS DECIMAL(38,18)),['expected:1'],['actual:1'])
	) v(category, field_result, id, region, expected_raw_key, actual_raw_key, field, expected, actual, delta, tolerance, expected_row_ids, actual_row_ids)`); err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/findings.parquet"
	if err := s.SnapshotParquet(t.Context(), "findings_edges", path); err != nil {
		t.Fatal(err)
	}
	return path, s
}

func TestFindingsQueryFilterDeterministicPage(t *testing.T) {
	path, s := persistedFindingsFixture(t)
	page, err := s.QueryFindingsPage(t.Context(), path, FindingsQuery{Category: "value_discrepancy", Field: "amount", Offset: 1, Limit: 1}, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 || len(page.Rows) != 1 || page.Rows[0]["id"] != "2" {
		t.Fatalf("page = %+v", page)
	}
}

func TestFindingsQueryEmptyPage(t *testing.T) {
	path, s := persistedFindingsFixture(t)
	page, err := s.QueryFindingsPage(t.Context(), path, FindingsQuery{Category: "missing", Limit: 10}, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 0 || len(page.Rows) != 0 {
		t.Fatalf("empty page = %+v", page)
	}
}

func TestFindingsQueryDecimalFilterAndCompleteKey(t *testing.T) {
	path, s := persistedFindingsFixture(t)
	page, err := s.QueryFindingsPage(t.Context(), path, FindingsQuery{Key: map[string]string{"id": "2", "region": "CA"}, Limit: 10}, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || page.Rows[0]["delta"] == nil {
		t.Fatalf("decimal page = %+v", page)
	}
}

func TestFindingsQueryRejectsOversizedLimitAndValueBudget(t *testing.T) {
	path, s := persistedFindingsFixture(t)
	if _, err := s.QueryFindingsPage(t.Context(), path, FindingsQuery{Limit: findingsPageLimit + 1}, 1<<20); err == nil {
		t.Fatal("oversized findings page limit accepted")
	}
	if _, err := s.QueryFindingsPage(t.Context(), path, FindingsQuery{Limit: 1}, 1); !errors.Is(err, ErrPageTooLarge) {
		t.Fatalf("findings byte budget error = %v, want ErrPageTooLarge", err)
	}
}
