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
	page, err := s.QueryAffectedPage(ctx, path, cols, AffectedRowsQuery{Kind: AffectedKindWhitespace, Column: "code", Offset: 0, Limit: 100}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 36 || len(page.RowIndexes) != 36 {
		t.Fatalf("total %d, page rows %d; want 36", page.Total, len(page.RowIndexes))
	}
	if page.RowIndexes[0] != 0 || page.RowIndexes[1] != 7 {
		t.Fatalf("first indexes %v", page.RowIndexes[:2])
	}
	// With 10-row pages, flagged offset 10 starts at snapshot row 70, and row 105
	// (the 6th flagged row on that page) lies beyond the first page.
	second, err := s.QueryAffectedPage(ctx, path, cols, AffectedRowsQuery{Kind: AffectedKindWhitespace, Column: "code", Offset: 10, Limit: 10}, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := []int64{70, 77, 84, 91, 98, 105, 112, 119, 126, 133}
	if len(second.RowIndexes) != len(want) {
		t.Fatalf("offset 10 indexes %v, want %v", second.RowIndexes, want)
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

// Method: 250 rows where id = i % 240, so rows 240..249 repeat rows 0..9 exactly.
// Groups of two give 20 members and 10 extra copies. The query total must equal
// the profile's duplicate issue count (members), and a twin pair beyond the first
// page must sit next to its twin and in first-occurrence group order.
func duplicateFixture(t *testing.T) (*Store, string, []domain.Column) {
	t.Helper()
	s := openTestStore(t)
	path := filepath.Join(t.TempDir(), "dups.parquet")
	q := `COPY (SELECT (i % 240) AS id, 'AC-' || (i % 240) AS code FROM range(250) t(i)) TO ` + quoteLiteral(path) + ` (FORMAT PARQUET)`
	if err := s.ExecSQL(context.Background(), q); err != nil {
		t.Fatal(err)
	}
	return s, path, []domain.Column{{Name: "id", Type: domain.ColumnTypeInteger}, {Name: "code"}}
}

func TestDuplicateRowsListEveryMemberAndMatchProfileCount(t *testing.T) {
	s, path, cols := duplicateFixture(t)
	ctx := context.Background()
	profile, err := s.ProfileSnapshot(ctx, "ds", path, cols)
	if err != nil {
		t.Fatal(err)
	}
	var issueCount int64 = -1
	for _, issue := range profile.Issues {
		if issue.Type == domain.IssueTypeDuplicateRows {
			issueCount = issue.AffectedRows
		}
	}
	if profile.DuplicateRows != 10 || issueCount != 20 {
		t.Fatalf("profile extra copies %d, issue members %d; want 10 and 20", profile.DuplicateRows, issueCount)
	}
	page, err := s.QueryAffectedPage(ctx, path, cols, AffectedRowsQuery{Kind: AffectedKindDuplicateRows, Offset: 0, Limit: 100}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != issueCount || len(page.RowIndexes) != 20 {
		t.Fatalf("total %d, rows %d; want issue count %d", page.Total, len(page.RowIndexes), issueCount)
	}
	// Groups are ordered by first occurrence and each twin pair is adjacent.
	if page.RowIndexes[0] != 0 || page.RowIndexes[1] != 240 || page.RowIndexes[2] != 1 || page.RowIndexes[3] != 241 {
		t.Fatalf("group order %v", page.RowIndexes[:4])
	}
	// Offset 10 with 10-row pages lands on the second half: the page holds
	// snapshot rows 5, 245, 6, 246, ... and includes the group that starts at row 9.
	later, err := s.QueryAffectedPage(ctx, path, cols, AffectedRowsQuery{Kind: AffectedKindDuplicateRows, Offset: 10, Limit: 10}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if later.RowIndexes[0] != 5 || later.RowIndexes[1] != 245 || later.Total != 20 {
		t.Fatalf("later page %v total %d", later.RowIndexes, later.Total)
	}
	if later.Rows[0]["code"] != "AC-5" || later.Rows[1]["code"] != "AC-5" {
		t.Fatalf("twins not shown together: %#v", later.Rows[:2])
	}
}

func TestAffectedRowsRejectsUnknownKindColumnAndBadWindow(t *testing.T) {
	s, path, cols := affectedFixture(t)
	ctx := context.Background()
	if _, err := s.QueryAffectedPage(ctx, path, cols, AffectedRowsQuery{Kind: AffectedKindWhitespace, Column: "nope", Limit: 10}, 0); err == nil {
		t.Fatal("unknown column accepted")
	}
	if _, err := s.QueryAffectedPage(ctx, path, cols, AffectedRowsQuery{Kind: "blank", Limit: 10}, 0); err == nil {
		t.Fatal("unknown kind accepted")
	}
	if _, err := s.QueryAffectedPage(ctx, path, cols, AffectedRowsQuery{Kind: AffectedKindWhitespace, Column: "code", Offset: -1, Limit: 10}, 0); err == nil {
		t.Fatal("negative offset accepted")
	}
	if _, err := s.QueryAffectedPage(ctx, path, cols, AffectedRowsQuery{Kind: AffectedKindWhitespace, Column: "code", Limit: 0}, 0); err == nil {
		t.Fatal("zero limit accepted")
	}
}
