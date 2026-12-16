package duckdb

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"datamancer/src/backend/domain"
)

func TestPublicSnapshotProjectionDoesNotFallbackToStar(t *testing.T) {
	s := openTestStore(t)
	ds := snapshotOf(t, s, "ordinal_only", `SELECT 0 AS "__datamancer_source_ordinal"`)
	query, err := s.publicSnapshotQuery(t.Context(), ds.SnapshotPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(query, "SELECT *") || !strings.Contains(query, "SELECT FROM") {
		t.Fatalf("unsafe public projection: %s", query)
	}
}

func previewFixture(t *testing.T) (*Store, *domain.Dataset) {
	t.Helper()
	s := openTestStore(t)
	ctx := t.Context()
	// 2,000 rows: n counts down, so the sorted result's first rows are the
	// input's last rows.
	if err := s.ExecSQL(ctx, `CREATE TABLE input AS SELECT 2000 - i AS n, 'row ' || i AS label,
		CASE WHEN i % 4 = 0 THEN NULL ELSE ' x ' END AS padded FROM range(2000) r(i)`); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "preview.parquet")
	if err := s.SnapshotParquet(ctx, "input", path); err != nil {
		t.Fatal(err)
	}
	if err := s.OpenParquetView(ctx, path, "snapshot"); err != nil {
		t.Fatal(err)
	}
	columns, err := s.DescribeTable(ctx, "snapshot")
	if err != nil {
		t.Fatal(err)
	}
	return s, &domain.Dataset{ID: "in", Name: "input", SnapshotPath: path, Columns: columns, RowCount: 2000}
}

func TestPreviewHidesSourceOrdinalAfterSingleInputStep(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	if err := s.ExecSQL(ctx, `CREATE TABLE ordinal_input AS SELECT i AS id, i AS "__datamancer_source_ordinal" FROM range(3) r(i)`); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "ordinal-preview.parquet")
	if err := s.SnapshotParquet(ctx, "ordinal_input", path); err != nil {
		t.Fatal(err)
	}
	input := &domain.Dataset{SnapshotPath: path, Columns: []domain.Column{{Name: "id"}}, RowCount: 3, Meta: map[string]string{"sourceOrdinal": "true"}}
	preview, err := s.Preview(ctx, input, domain.TransformSpec{Op: domain.OpSelectColumns, Params: map[string]any{"columns": []any{"id"}}}, nil, 3, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	for _, column := range preview.After.Columns {
		if column.Name == SourceOrdinalColumn {
			t.Fatal("preview exposed source ordinal column")
		}
	}
	for _, row := range preview.After.Rows {
		if _, ok := row[SourceOrdinalColumn]; ok {
			t.Fatal("preview row exposed source ordinal")
		}
	}
}

func TestPreviewShowsRealResultAndFullCounts(t *testing.T) {
	s, input := previewFixture(t)
	ctx := t.Context()

	sorted, err := s.Preview(ctx, input, domain.TransformSpec{Op: domain.OpSortRows, Params: map[string]any{"column": "n"}}, nil, 5, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(sorted.After.Rows[0]["n"]) != "1" || len(sorted.After.Rows) != 5 || fmt.Sprint(sorted.Before.Rows[0]["n"]) != "2000" {
		t.Fatalf("sorted preview must show the real first rows: before %v after %v", sorted.Before.Rows[0], sorted.After.Rows[0])
	}

	filtered, err := s.Preview(ctx, input, domain.TransformSpec{Op: domain.OpFilterRows, Params: map[string]any{"expression": "n > 1500"}}, nil, 10, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if filtered.Summary.TotalRows != 2000 || filtered.Summary.RemovedRows != 1500 || len(filtered.After.Rows) != 10 {
		t.Fatalf("filter summary must count the full dataset: %+v", filtered.Summary)
	}

	trimmed, err := s.Preview(ctx, input, domain.TransformSpec{Column: "padded", Op: domain.OpTrim}, nil, 3, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	// " x " → "x" changes; a null stays null.
	if trimmed.Summary.ChangedRows != 1500 || len(trimmed.Summary.ColumnDiffs) != 1 || trimmed.Summary.ColumnDiffs[0].NullsBefore != 500 || trimmed.Summary.ColumnDiffs[0].NullsAfter != 500 {
		t.Fatalf("trim summary: %+v", trimmed.Summary)
	}

	derived, err := s.Preview(ctx, input, domain.TransformSpec{Op: domain.OpDerived, OutputColumn: "copy", Params: map[string]any{"expression": "label"}}, nil, 2, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if derived.Summary.ChangedRows != 2000 || derived.After.Rows[0]["copy"] != "row 0" {
		t.Fatalf("derived column counts as changed: %+v %v", derived.Summary, derived.After.Rows[0])
	}

	if _, err := s.Preview(ctx, input, domain.TransformSpec{Column: "label", Op: domain.OpTrim}, nil, 1000, 100); !errors.Is(err, ErrPageTooLarge) {
		t.Fatalf("oversized page: %v", err)
	}
	if _, err := s.Preview(ctx, input, domain.TransformSpec{Column: "label", Op: "not-real"}, nil, 10, 1<<20); err == nil {
		t.Fatal("unknown operation previewed")
	}
}
