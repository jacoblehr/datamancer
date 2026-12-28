package duckdb

import (
	"path/filepath"
	"testing"

	"datamancer/src/backend/domain"
)

// Trim is a text-only fix: a padded "00123" is trimmed to "00123" and stays
// distinct from "123". The preview counts changed rows over the whole input,
// and the input snapshot is not modified by previewing.
func TestPreviewTrimKeepsLeadingZerosDistinctAndCountsWholeInput(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	if err := s.ExecSQL(ctx, `CREATE TABLE ids AS SELECT * FROM (VALUES
		(' 00123 '), ('123'), ('  123'), ('00123'), ('plain')) AS v(customer_id)`); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "trim.parquet")
	if err := s.SnapshotParquet(ctx, "ids", path); err != nil {
		t.Fatal(err)
	}
	if err := s.OpenParquetView(ctx, path, "snapshot"); err != nil {
		t.Fatal(err)
	}
	columns, err := s.DescribeTable(ctx, "snapshot")
	if err != nil {
		t.Fatal(err)
	}
	input := &domain.Dataset{ID: "ids", SnapshotPath: path, Columns: columns, RowCount: 5}

	diff, err := s.Preview(ctx, input, domain.TransformSpec{Column: "customer_id", Op: domain.OpTrim}, nil, 5, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	// Rows 1 and 3 are padded; the other three are already clean.
	if got := diff.Summary.ChangedRows; got != 2 {
		t.Fatalf("changed rows = %d, want 2 (padded rows only)", got)
	}
	if got := diff.Summary.TotalRows; got != 5 {
		t.Fatalf("total rows = %d, want the whole input (5)", got)
	}
	want := []string{"00123", "123", "123", "00123", "plain"}
	for i, row := range diff.After.Rows {
		if got := row["customer_id"]; got != want[i] {
			t.Fatalf("after row %d = %v, want %q", i, got, want[i])
		}
	}
	if diff.After.Rows[0]["customer_id"] == diff.After.Rows[1]["customer_id"] {
		t.Fatalf("00123 and 123 collapsed to one value: %v", diff.After.Rows[0]["customer_id"])
	}
}
