package duckdb

import (
	"context"
	"path/filepath"
	"testing"

	"datamancer/src/backend/domain"
)

// Method: a 250-row snapshot where every seventh id has a padded code and some
// ids are NULL. The flagged set is checked against an independent count, and a
// page past the first 100 rows must hold the match at snapshot row 105.
func affectedFixture(t *testing.T) (*Store, string, []domain.Column) {
	t.Helper()
	s := openTestStore(t)
	path := filepath.Join(t.TempDir(), "affected.parquet")
	q := `COPY (SELECT i AS id,
	        CASE WHEN i % 7 = 0 THEN ' AC-' || i || ' ' WHEN i = 3 THEN NULL ELSE 'AC-' || i END AS code
	      FROM range(250) t(i)) TO ` + quoteLiteral(path) + ` (FORMAT PARQUET)`
	if err := s.ExecSQL(context.Background(), q); err != nil {
		t.Fatal(err)
	}
	return s, path, []domain.Column{{Name: "id", Type: domain.ColumnTypeInteger}, {Name: "code"}}
}

func TestWhitespacePageCountsAndPagesPastFirstPage(t *testing.T) {
	s, path, cols := affectedFixture(t)
	ctx := context.Background()
	// Flagged: ids 0,7,...,245 (36 rows); NULL at id 3 is not flagged.
	page, err := s.QueryWhitespacePage(ctx, path, cols, AffectedRowsQuery{Column: "code", Offset: 0, Limit: 100}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 36 || len(page.RowIndexes) != 36 {
		t.Fatalf("total %d, page rows %d; want 36", page.Total, len(page.RowIndexes))
	}
	if page.RowIndexes[0] != 0 || page.RowIndexes[1] != 7 {
		t.Fatalf("first indexes %v", page.RowIndexes[:2])
	}
	// With 10-row pages, flagged offset 10 starts at snapshot row 70 and row 105
	// (the 16th flagged row, position 5 of that page) lies on a later page than the first.
	second, err := s.QueryWhitespacePage(ctx, path, cols, AffectedRowsQuery{Column: "code", Offset: 10, Limit: 10}, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := []int64{70, 77, 84, 91, 98, 105, 112, 119, 126, 133}
	if len(second.RowIndexes) != 10 || second.RowIndexes[5] != 105 {
		t.Fatalf("offset 10 indexes %v", second.RowIndexes)
	}
	for i := range want {
		if second.RowIndexes[i] != want[i] {
			t.Fatalf("offset 10 indexes %v, want %v", second.RowIndexes, want)
		}
	}
	if got := second.Rows[5]["code"]; got != " AC-105 " {
		t.Fatalf("row 105 code %#v", got)
	}
	if second.Total != 36 {
		t.Fatalf("total on later page %d, want 36", second.Total)
	}
}

func TestWhitespacePageRejectsUnknownColumnAndBadWindow(t *testing.T) {
	s, path, cols := affectedFixture(t)
	ctx := context.Background()
	if _, err := s.QueryWhitespacePage(ctx, path, cols, AffectedRowsQuery{Column: "nope", Limit: 10}, 0); err == nil {
		t.Fatal("unknown column accepted")
	}
	if _, err := s.QueryWhitespacePage(ctx, path, cols, AffectedRowsQuery{Column: "code", Offset: -1, Limit: 10}, 0); err == nil {
		t.Fatal("negative offset accepted")
	}
	if _, err := s.QueryWhitespacePage(ctx, path, cols, AffectedRowsQuery{Column: "code", Limit: 0}, 0); err == nil {
		t.Fatal("zero limit accepted")
	}
}
