package duckdb

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"datamancer/src/backend/domain"
)

// Sampling the rows a dedup removes must work on a wide snapshot larger than
// the engine budget. Twins sit most of the file apart.
func TestPreviewDedupSampleStaysWithinMemoryBudget(t *testing.T) {
	const rows, distinct, width, budget = 300_000, 270_000, 12, "256MB"
	t.Setenv("DATAMANCER_DUCKDB_MEMORY", budget)
	t.Setenv("DATAMANCER_DUCKDB_THREADS", "8")
	store, err := OpenIn("", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	columns := make([]domain.Column, width)
	selects := make([]string, width)
	for i := range columns {
		columns[i] = domain.Column{Name: fmt.Sprintf("c%d", i), Type: domain.ColumnTypeString}
		selects[i] = fmt.Sprintf("md5('%d-' || (i %% %d)) AS c%d", i, distinct, i)
	}
	path := filepath.Join(t.TempDir(), "wide.parquet")
	copySQL := fmt.Sprintf("COPY (SELECT %s FROM range(%d) t(i)) TO %s (FORMAT PARQUET)", strings.Join(selects, ", "), rows, quoteLiteral(path))
	if _, err := store.db.Exec(copySQL); err != nil {
		t.Fatal(err)
	}
	input := &domain.Dataset{ID: "wide", SnapshotPath: path, Columns: columns, RowCount: rows}

	sample, err := store.removedSample(context.Background(), input, domain.TransformSpec{Op: domain.OpDedupRows}, 25, 16<<20)
	if err != nil {
		t.Fatal(err)
	}
	if sample == nil || len(sample.Rows) != 25 {
		t.Fatalf("sample = %v, want 25 rows", sample)
	}
	var threads int
	if err := store.db.QueryRow("SELECT current_setting('threads')").Scan(&threads); err != nil || threads != 8 {
		t.Fatalf("threads = %d (%v), want the budget's 8 restored", threads, err)
	}
}
