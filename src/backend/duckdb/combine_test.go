package duckdb

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"datamancer/src/backend/domain"
)

func snapshotOf(t *testing.T, s *Store, name, query string) *domain.Dataset {
	t.Helper()
	ctx := t.Context()
	if err := s.ExecSQL(ctx, "CREATE TABLE "+quoteIdent(name)+" AS "+query); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), name+".parquet")
	if err := s.SnapshotParquet(ctx, name, path); err != nil {
		t.Fatal(err)
	}
	columns, err := s.DescribeTable(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	var rows int64
	if err := s.DB().QueryRowContext(ctx, "SELECT count(*) FROM "+quoteIdent(name)).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	return &domain.Dataset{ID: name, Name: name, SnapshotPath: path, Columns: columns, RowCount: rows}
}

func TestUnionAlwaysExcludesPhysicalSourceOrdinal(t *testing.T) {
	s := openTestStore(t)
	left := snapshotOf(t, s, "union_legacy_left", `SELECT 1 AS id, 11 AS "__datamancer_source_ordinal"`)
	right := snapshotOf(t, s, "union_legacy_right", `SELECT 2 AS id, 22 AS "__datamancer_source_ordinal"`)
	left.Columns = []domain.Column{{Name: "id"}}
	right.Columns = []domain.Column{{Name: "id"}}
	left.Meta = nil
	right.Meta = nil
	query, err := combineSQL(left, right, domain.TransformSpec{Op: domain.OpUnion})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CreateViewAs(t.Context(), "union_legacy_result", query); err != nil {
		t.Fatal(err)
	}
	columns, err := s.DescribeTable(t.Context(), "union_legacy_result")
	if err != nil {
		t.Fatal(err)
	}
	for _, column := range columns {
		if column.Name == SourceOrdinalColumn {
			t.Fatal("union exposed source ordinal with stale metadata")
		}
	}
}

func TestJoinAndUnionReferenceDatasets(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	orders := snapshotOf(t, s, "orders", `SELECT * FROM (VALUES (3, 'c', 30), (1, 'a', 10), (2, 'b', 20), (NULL, 'z', 0), (1, 'a2', 11)) v(customer, note, amount)`)
	customers := snapshotOf(t, s, "customers", `SELECT * FROM (VALUES (1, 'Ada', 'x'), (2, 'Bob', 'y'), (NULL, 'Nobody', 'n'), (2, 'Bob again', 'y2')) v(customer, name, note)`)
	resolve := func(id string) (*domain.Dataset, error) {
		if id == "customers" {
			return customers, nil
		}
		return nil, fmt.Errorf("unknown %q", id)
	}
	run := func(spec domain.TransformSpec) []domain.Row {
		t.Helper()
		query, cleanup, err := s.TransformRelation(ctx, orders, spec, resolve)
		if err != nil {
			t.Fatal(err)
		}
		defer cleanup()
		if err := s.CreateViewAs(ctx, "combined", query); err != nil {
			t.Fatal(err)
		}
		got, err := s.LoadRows(ctx, "combined", 0)
		if err != nil {
			t.Fatal(err)
		}
		return got.Rows
	}
	// By default a reference that repeats a key is refused: the join would add rows.
	_, _, err := s.TransformRelation(ctx, orders, domain.TransformSpec{Op: domain.OpJoin, Params: map[string]any{"dataset": "customers", "on": []any{"customer"}}}, resolve)
	if err == nil || !strings.Contains(err.Error(), "customer=2") || !strings.Contains(err.Error(), "matches: many") {
		t.Fatalf("repeated reference key: %v", err)
	}
	inner := run(domain.TransformSpec{Op: domain.OpJoin, Params: map[string]any{"dataset": "customers", "on": []any{"customer"}, "matches": "many"}})
	// Input order kept; customer 2 matches twice; null and unmatched keys dropped;
	// the reference's "note" collides and becomes note_right.
	want := `[{"amount":10,"customer":1,"name":"Ada","note":"a","note_right":"x"},{"amount":20,"customer":2,"name":"Bob","note":"b","note_right":"y"},{"amount":20,"customer":2,"name":"Bob again","note":"b","note_right":"y2"},{"amount":11,"customer":1,"name":"Ada","note":"a2","note_right":"x"}]`
	if jsonText(inner) != want {
		t.Fatalf("inner join:\n%s\nwant\n%s", jsonText(inner), want)
	}
	left := run(domain.TransformSpec{Op: domain.OpJoin, Params: map[string]any{"dataset": "customers", "on": "customer", "how": "left", "matches": "many"}})
	if len(left) != 6 || fmt.Sprint(left[0]["customer"]) != "3" || left[0]["name"] != nil {
		t.Fatalf("left join keeps unmatched rows first-in-order with nulls: %s", jsonText(left))
	}
	union := run(domain.TransformSpec{Op: domain.OpUnion, Params: map[string]any{"dataset": "customers"}})
	if len(union) != 9 || union[0]["note"] != "c" || union[5]["name"] != "Ada" || union[5]["amount"] != nil || union[0]["name"] != nil {
		t.Fatalf("union by name: %s", jsonText(union))
	}
	for name, spec := range map[string]domain.TransformSpec{
		"missing dataset": {Op: domain.OpJoin, Params: map[string]any{"on": "customer"}},
		"unknown dataset": {Op: domain.OpJoin, Params: map[string]any{"dataset": "nope", "on": "customer"}},
		"no keys":         {Op: domain.OpJoin, Params: map[string]any{"dataset": "customers"}},
		"bad key":         {Op: domain.OpJoin, Params: map[string]any{"dataset": "customers", "on": "amount"}},
		"bad how":         {Op: domain.OpJoin, Params: map[string]any{"dataset": "customers", "on": "customer", "how": "outer"}},
		"bad matches":     {Op: domain.OpJoin, Params: map[string]any{"dataset": "customers", "on": "customer", "matches": "all", "how": "left"}},
	} {
		if _, _, err := s.TransformRelation(ctx, orders, spec, resolve); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// A join that drops one row and repeats another has the input's row count; the
// preview must still report both, and no positional "changed" count.
func TestPreviewJoinReportsDroppedAndAddedRows(t *testing.T) {
	s := openTestStore(t)
	people := snapshotOf(t, s, "people", `SELECT * FROM (VALUES (1, 'a'), (2, 'b'), (3, 'c'), (NULL, 'd')) v(id, name)`)
	tags := snapshotOf(t, s, "tags", `SELECT * FROM (VALUES (1, 'x'), (1, 'y'), (1, 'z'), (2, 'w')) v(id, tag)`)
	resolve := func(string) (*domain.Dataset, error) { return tags, nil }
	for how, want := range map[string]struct{ removed, added int64 }{"inner": {2, 2}, "left": {0, 2}} {
		spec := domain.TransformSpec{Op: domain.OpJoin, Params: map[string]any{"dataset": "tags", "on": "id", "how": how, "matches": "many"}}
		got, err := s.Preview(t.Context(), people, spec, resolve, 10, 1<<20)
		if err != nil {
			t.Fatal(err)
		}
		if got.Summary.RemovedRows != want.removed || got.Summary.AddedRows != want.added || got.Summary.ChangedRows != 0 {
			t.Fatalf("%s join: %+v", how, got.Summary)
		}
	}
}
