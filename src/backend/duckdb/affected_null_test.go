package duckdb

import (
	"context"
	"path/filepath"
	"testing"

	"datamancer/src/backend/domain"
)

// Method: 250 rows where every even id has a NULL code, so 125 nulls. The
// high_null_rate issue's affectedRows must equal the query total, and a page
// past the first one must hold nulls from the later snapshot rows.
func TestNullRowsMatchHighNullRateIssueCount(t *testing.T) {
	s := openTestStore(t)
	path := filepath.Join(t.TempDir(), "nulls.parquet")
	q := `COPY (SELECT i AS id, CASE WHEN i % 2 = 0 THEN NULL ELSE 'AC-' || i END AS code FROM range(250) t(i)) TO ` + quoteLiteral(path) + ` (FORMAT PARQUET)`
	if err := s.ExecSQL(context.Background(), q); err != nil {
		t.Fatal(err)
	}
	cols := []domain.Column{{Name: "id", Type: domain.ColumnTypeInteger}, {Name: "code"}}
	ctx := context.Background()
	profile, err := s.ProfileSnapshot(ctx, "ds", path, cols)
	if err != nil {
		t.Fatal(err)
	}
	var issueCount int64 = -1
	for _, issue := range profile.Issues {
		if issue.Type == domain.IssueTypeHighNullRate && issue.Column == "code" {
			issueCount = issue.AffectedRows
		}
	}
	if issueCount != 125 {
		t.Fatalf("high_null_rate affected rows %d, want 125", issueCount)
	}
	page, err := s.QueryAffectedPage(ctx, path, cols, AffectedRowsQuery{Kind: AffectedKindNull, Column: "code", Offset: 10, Limit: 10}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != issueCount {
		t.Fatalf("total %d, issue count %d", page.Total, issueCount)
	}
	// Nulls sit at even snapshot rows; offset 10 starts at row 20.
	if len(page.RowIndexes) != 10 || page.RowIndexes[0] != 20 || page.RowIndexes[9] != 38 {
		t.Fatalf("page indexes %v", page.RowIndexes)
	}
	if page.Rows[0]["code"] != nil {
		t.Fatalf("flagged row is not null: %#v", page.Rows[0]["code"])
	}
}

// Method: the duplicate fixture has ten twin pairs, so the issue must count all
// twenty members and report ten extra copies in plural wording.
func TestDuplicateIssueCountsMembersAndMessage(t *testing.T) {
	s, path, cols := duplicateFixture(t)
	profile, err := s.ProfileSnapshot(context.Background(), "ds", path, cols)
	if err != nil {
		t.Fatal(err)
	}
	for _, issue := range profile.Issues {
		if issue.Type == domain.IssueTypeDuplicateRows {
			want := "20 rows are exact duplicates of another row (10 extra copies)"
			if issue.Message != want || issue.AffectedRows != 20 {
				t.Fatalf("message %q affected %d, want %q and 20", issue.Message, issue.AffectedRows, want)
			}
			return
		}
	}
	t.Fatal("no duplicate-rows issue")
}
