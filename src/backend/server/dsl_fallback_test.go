package server

import (
	"fmt"
	"path/filepath"
	"testing"

	"refinery/src/backend/domain"
)

// A DSL comparison over a value whose fmt.Sscanf semantics SQL does not
// reproduce natively ("1p5" is 1·2⁵ = 32) is evaluated by the Sscanf UDF,
// still in DuckDB.
func TestDSLFilterHandlesExoticNumbersInSQL(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	input := replayImport(t, s, dir, "exotic.csv", "a\n1p5\n7\nabc\n")
	if input.SnapshotPath == "" {
		t.Fatal("CSV import should be snapshot-backed")
	}
	spec := domain.TransformSpec{Op: domain.OpFilterRows, Params: map[string]any{"expression": "a > 10"}}
	out, err := s.applyDatasetTransform(t.Context(), &input, spec)
	if err != nil {
		t.Fatalf("transform: %v", err)
	}
	if out.SnapshotPath == "" || out.RowCount != 1 {
		t.Fatalf("want a snapshot keeping only 1p5, got snapshot=%q rows=%d", out.SnapshotPath, out.RowCount)
	}
	kept, err := s.duckDB.LoadSnapshotRows(t.Context(), out.SnapshotPath, 0)
	if err != nil || fmt.Sprint(kept.Rows[0]["a"]) != "1p5" {
		t.Fatalf("kept %v, %v", kept, err)
	}

	// Ordinary data stays on the disk-backed SQL path.
	plain := replayImport(t, s, dir, "plain.csv", "a\n12\n7\nabc\n")
	out, err = s.applyDatasetTransform(t.Context(), &plain, spec)
	if err != nil {
		t.Fatal(err)
	}
	if out.SnapshotPath == "" || out.RowCount != 1 {
		t.Fatalf("want SQL snapshot with 1 row, got snapshot=%q rows=%d", out.SnapshotPath, out.RowCount)
	}
}
