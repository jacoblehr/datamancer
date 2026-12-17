package duckdb

import (
	"testing"
)

func TestQuerySnapshotOrdinalsFiltersReservedColumnAndReportsAbsentRows(t *testing.T) {
	s := openTestStore(t)
	path := t.TempDir() + "/source.parquet"
	if err := s.ExecSQL(t.Context(), `CREATE TABLE source_rows AS SELECT * FROM (VALUES (0::BIGINT, 'a'), (2::BIGINT, 'b')) v("__datamancer_source_ordinal", name)`); err != nil {
		t.Fatal(err)
	}
	if err := s.SnapshotParquet(t.Context(), "source_rows", path); err != nil {
		t.Fatal(err)
	}
	rows, total, err := s.QuerySnapshotOrdinals(t.Context(), path, []int64{2, 9}, 50, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(rows) != 1 {
		t.Fatalf("total/rows = %d/%d", total, len(rows))
	}
	if _, ok := rows[2][SourceOrdinalColumn]; ok {
		t.Fatalf("reserved ordinal present: %#v", rows[2])
	}
	if rows[2]["name"] != "b" {
		t.Fatalf("row = %#v", rows[2])
	}
}
