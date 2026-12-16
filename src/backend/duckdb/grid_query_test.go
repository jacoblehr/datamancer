package duckdb

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"datamancer/src/backend/domain"
)

func gridFixture(t *testing.T) (*Store, string, []domain.Column) {
	t.Helper()
	s := openTestStore(t)
	path := filepath.Join(t.TempDir(), "grid.parquet")
	// 2,000 rows so matches lie far beyond the first page.
	q := `COPY (SELECT i AS id,
	        CASE WHEN i % 500 = 7 THEN 'Needle ' || i WHEN i % 10 = 0 THEN NULL ELSE 'row ' || i END AS label,
	        CASE i % 3 WHEN 0 THEN 'North' WHEN 1 THEN 'South' ELSE '' END AS region
	      FROM range(2000) t(i)) TO ` + quoteLiteral(path) + ` (FORMAT PARQUET)`
	if err := s.ExecSQL(context.Background(), q); err != nil {
		t.Fatal(err)
	}
	cols := []domain.Column{{Name: "id", Type: domain.ColumnTypeInteger}, {Name: "label"}, {Name: "region"}}
	return s, path, cols
}

func TestGridQuerySearchesWholeSnapshot(t *testing.T) {
	s, path, cols := gridFixture(t)
	page, err := s.QueryGridPage(context.Background(), path, cols, GridQuery{Search: "needle", Limit: 100}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 4 || !reflect.DeepEqual(page.RowIndexes, []int64{7, 507, 1007, 1507}) {
		t.Fatalf("total %d indexes %v", page.Total, page.RowIndexes)
	}
	if _, ok := page.Rows[0][gridRowColumn]; ok {
		t.Fatal("row index column leaked into rows")
	}
}

func TestGridQueryFiltersAndSorts(t *testing.T) {
	s, path, cols := gridFixture(t)
	ctx := context.Background()

	// Value list with blanks: region '' rows (i % 3 == 2) plus North.
	page, err := s.QueryGridPage(ctx, path, cols, GridQuery{
		Filters: []GridFilter{{Column: "region", HasValues: true, Blank: true}},
		Limit:   5,
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 666 || page.RowIndexes[0] != 2 {
		t.Fatalf("blank region: total %d first %v", page.Total, page.RowIndexes)
	}

	// Numeric condition and descending sort.
	page, err = s.QueryGridPage(ctx, path, cols, GridQuery{
		Filters: []GridFilter{{Column: "id", Condition: ">= 1990"}},
		SortCol: "id", SortDir: "desc", Limit: 3,
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 10 || !reflect.DeepEqual(page.RowIndexes, []int64{1999, 1998, 1997}) {
		t.Fatalf("id >= 1990 desc: total %d indexes %v", page.Total, page.RowIndexes)
	}

	// Blank condition, and an empty value list keeps nothing.
	page, _ = s.QueryGridPage(ctx, path, cols, GridQuery{Filters: []GridFilter{{Column: "label", Condition: "blank"}}, Limit: 1}, 0)
	if page.Total != 200 {
		t.Fatalf("blank label: %d", page.Total)
	}
	page, _ = s.QueryGridPage(ctx, path, cols, GridQuery{Filters: []GridFilter{{Column: "label", HasValues: true}}, Limit: 1}, 0)
	if page.Total != 0 {
		t.Fatalf("empty value list: %d", page.Total)
	}

	// Paging past the first page keeps snapshot positions.
	page, _ = s.QueryGridPage(ctx, path, cols, GridQuery{Filters: []GridFilter{{Column: "region", Condition: "north"}}, Offset: 100, Limit: 2}, 0)
	if !reflect.DeepEqual(page.RowIndexes, []int64{300, 303}) {
		t.Fatalf("north page 2: %v", page.RowIndexes)
	}
}

func TestGridQueryRejectsUnknownColumnsAndLargePages(t *testing.T) {
	s, path, cols := gridFixture(t)
	ctx := context.Background()
	if _, err := s.QueryGridPage(ctx, path, cols, GridQuery{Filters: []GridFilter{{Column: `x" OR 1=1 --`, Condition: "a"}}, Limit: 1}, 0); err == nil {
		t.Fatal("unknown filter column accepted")
	}
	if _, err := s.QueryGridPage(ctx, path, cols, GridQuery{SortCol: "nope", Limit: 1}, 0); err == nil {
		t.Fatal("unknown sort column accepted")
	}
	if _, err := s.QueryGridPage(ctx, path, cols, GridQuery{Limit: 1000}, 100); !errors.Is(err, ErrPageTooLarge) {
		t.Fatalf("page budget: %v", err)
	}
}

// The UI's "Make this a step" (views/grid/toSteps.ts) writes these WHERE
// clauses; they must keep the same rows as the grid query.
func TestGridQueryMatchesSavedStepSQL(t *testing.T) {
	s, path, cols := gridFixture(t)
	ctx := context.Background()
	cases := []struct {
		filter GridFilter
		where  string
	}{
		{GridFilter{Column: "id", Condition: ">= 1990"},
			`CASE WHEN TRY_CAST(NULLIF(coalesce(CAST("id" AS VARCHAR), ''), '') AS DOUBLE) IS NOT NULL THEN TRY_CAST(NULLIF(coalesce(CAST("id" AS VARCHAR), ''), '') AS DOUBLE) >= 1990 ELSE coalesce(CAST("id" AS VARCHAR), '') >= '1990' END`},
		{GridFilter{Column: "region", HasValues: true, Values: []string{"North"}, Blank: true},
			`coalesce(CAST("region" AS VARCHAR), '') IN ('North') OR (coalesce(CAST("region" AS VARCHAR), '') = '')`},
		{GridFilter{Column: "label", Condition: "needle"},
			`contains(lower(coalesce(CAST("label" AS VARCHAR), '')), 'needle')`},
		{GridFilter{Column: "label", Condition: "< row 5"},
			`coalesce(CAST("label" AS VARCHAR), '') < 'row 5'`},
	}
	for _, tc := range cases {
		page, err := s.QueryGridPage(ctx, path, cols, GridQuery{Filters: []GridFilter{tc.filter}, Limit: 1}, 0)
		if err != nil {
			t.Fatal(err)
		}
		var want int64
		q := "SELECT count(*) FROM read_parquet(" + quoteLiteral(path) + ") input WHERE " + tc.where
		if err := s.db.QueryRowContext(ctx, q).Scan(&want); err != nil {
			t.Fatal(err)
		}
		if page.Total != want || want == 0 {
			t.Errorf("%+v: grid %d, step SQL %d", tc.filter, page.Total, want)
		}
	}
}

func TestGridQueryDistinguishesSpacedSelections(t *testing.T) {
	s, path, cols := gridFixture(t)
	q := GridQuery{Filters: []GridFilter{{Column: "region", HasValues: true, Values: []string{"North", "South West"}}}, Limit: 1}
	page, err := s.QueryGridPage(t.Context(), path, cols, q, 0)
	if err != nil || page.Total != 667 {
		t.Fatalf("North selection: %+v (%v)", page, err)
	}
	q.Filters[0].Values = []string{"North South", "West"}
	page, err = s.QueryGridPage(t.Context(), path, cols, q, 0)
	if err != nil || page.Total != 0 {
		t.Fatalf("second selection reused North matches: %+v (%v)", page, err)
	}
}

func TestGridQueryKeepsUserColumnsNamedLikeRowIndices(t *testing.T) {
	s := openTestStore(t)
	path := filepath.Join(t.TempDir(), "grid.parquet")
	if err := s.ExecSQL(t.Context(), `COPY (SELECT 'a' AS "__DATAMANCER_ROW", 7 AS "FILE_ROW_NUMBER") TO `+quoteLiteral(path)+` (FORMAT PARQUET)`); err != nil {
		t.Fatal(err)
	}
	cols := []domain.Column{{Name: "__DATAMANCER_ROW"}, {Name: "FILE_ROW_NUMBER", Type: domain.ColumnTypeInteger}}
	page, err := s.QueryGridPage(t.Context(), path, cols, GridQuery{Search: "a", Limit: 1}, 0)
	if err != nil || page.Total != 1 || page.RowIndexes[0] != 0 || page.Rows[0]["__DATAMANCER_ROW"] != "a" || len(page.Rows[0]) != 2 {
		t.Fatalf("user columns or row index lost: %+v (%v)", page, err)
	}
}

// Paging through the same filter reuses its match table; a new filter
// replaces it.
func TestGridQueryCachesMatchesAcrossPages(t *testing.T) {
	s, path, cols := gridFixture(t)
	ctx := context.Background()
	q := GridQuery{Filters: []GridFilter{{Column: "region", Condition: "north"}}, Limit: 10}
	if _, err := s.QueryGridPage(ctx, path, cols, q, 0); err != nil {
		t.Fatal(err)
	}
	built := s.gridSeq
	q.Offset = 10
	page, err := s.QueryGridPage(ctx, path, cols, q, 0)
	if err != nil {
		t.Fatal(err)
	}
	if s.gridSeq != built || page.RowIndexes[0] != 30 {
		t.Fatalf("second page rebuilt matches (seq %d -> %d) or wrong rows %v", built, s.gridSeq, page.RowIndexes)
	}
	q.Filters[0].Condition = "south"
	if _, err := s.QueryGridPage(ctx, path, cols, q, 0); err != nil || s.gridSeq != built+1 {
		t.Fatalf("new filter did not rebuild: seq %d, %v", s.gridSeq, err)
	}
	var tables int
	if err := s.db.QueryRow("SELECT count(*) FROM duckdb_tables() WHERE table_name LIKE 'grid_matches_%'").Scan(&tables); err != nil || tables != 1 {
		t.Fatalf("match tables kept: %d (%v)", tables, err)
	}
}

func TestGridValueListTreatsMarkerTextLiterally(t *testing.T) {
	s := openTestStore(t)
	path := filepath.Join(t.TempDir(), "marker.parquet")
	q := `COPY (SELECT * FROM (VALUES (0, '__DATAMANCER_NULL__'), (1, ''), (2, 'x')) t(id, v)) TO ` + quoteLiteral(path) + ` (FORMAT PARQUET)`
	if err := s.ExecSQL(context.Background(), q); err != nil {
		t.Fatal(err)
	}
	cols := []domain.Column{{Name: "id", Type: domain.ColumnTypeInteger}, {Name: "v"}}
	for _, tc := range []struct {
		name   string
		filter GridFilter
		want   []int64
	}{
		{"literal only", GridFilter{Column: "v", HasValues: true, Values: []string{"__DATAMANCER_NULL__"}}, []int64{0}},
		{"blank only", GridFilter{Column: "v", HasValues: true, Blank: true}, []int64{1}},
		{"both", GridFilter{Column: "v", HasValues: true, Values: []string{"__DATAMANCER_NULL__"}, Blank: true}, []int64{0, 1}},
	} {
		page, err := s.QueryGridPage(context.Background(), path, cols, GridQuery{Filters: []GridFilter{tc.filter}, Limit: 10}, 0)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(page.RowIndexes, tc.want) {
			t.Fatalf("%s: got %v want %v", tc.name, page.RowIndexes, tc.want)
		}
	}
}
