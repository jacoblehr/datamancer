package duckdb

import (
	"testing"
)

func TestQuerySnapshotOrdinalsCapsReturnedDuplicateGroupAndReportsTotal(t *testing.T) {
	s := openTestStore(t)
	path := t.TempDir() + "/duplicate-source.parquet"
	if err := s.ExecSQL(t.Context(), `CREATE TABLE duplicate_source AS SELECT i::BIGINT AS "__datamancer_source_ordinal", 'duplicate' AS key FROM range(60) r(i)`); err != nil {
		t.Fatal(err)
	}
	if err := s.SnapshotParquet(t.Context(), "duplicate_source", path); err != nil {
		t.Fatal(err)
	}
	ordinals := make([]int64, 60)
	for i := range ordinals {
		ordinals[i] = int64(i)
	}
	rows, total, err := s.QuerySnapshotOrdinals(t.Context(), path, ordinals, 50, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if total != 60 || len(rows) != 50 {
		t.Fatalf("duplicate group total/rows = %d/%d", total, len(rows))
	}
}
