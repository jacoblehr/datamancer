package duckdb

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"datamancer/src/backend/domain"
)

// A wide snapshot larger than the engine budget must still profile, and its
// duplicate rows must still open. Twins sit half the file apart.
func TestProfileAndDuplicateRowsStayWithinMemoryBudget(t *testing.T) {
	const rows, width = 300_000, 12
	t.Setenv("DATAMANCER_DUCKDB_MEMORY", "256MB")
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
		selects[i] = fmt.Sprintf("md5('%d-' || (i %% %d)) AS c%d", i, rows/2, i)
	}
	path := filepath.Join(t.TempDir(), "wide.parquet")
	copySQL := fmt.Sprintf("COPY (SELECT %s FROM range(%d) t(i)) TO %s (FORMAT PARQUET)", strings.Join(selects, ", "), rows, quoteLiteral(path))
	if _, err := store.db.Exec(copySQL); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	if _, err := store.ProfileSnapshot(ctx, "wide", path, columns); err != nil {
		t.Fatalf("profile: %v", err)
	}
	page, err := store.QueryAffectedPage(ctx, path, columns, AffectedRowsQuery{Kind: AffectedKindDuplicateRows, Limit: 4}, 1<<20)
	if err != nil {
		t.Fatalf("affected rows: %v", err)
	}
	if page.Total != rows || fmt.Sprint(page.RowIndexes) != fmt.Sprintf("[0 %d 1 %d]", rows/2, rows/2+1) {
		t.Fatalf("total %d, rows %v", page.Total, page.RowIndexes)
	}
}
