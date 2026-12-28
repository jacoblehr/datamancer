package duckdb

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"datamancer/src/backend/domain"
)

// quotedSnapshot writes a snapshot whose path and column names contain quotes.
func quotedSnapshot(t *testing.T, s *Store, name, query string) *domain.Dataset {
	t.Helper()
	dir := "o'brien's data"
	if runtime.GOOS != "windows" { // Windows file names cannot hold a double quote.
		dir = `o'brien's "data"`
	}
	dir = filepath.Join(t.TempDir(), dir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name+".parquet")
	if _, err := s.db.ExecContext(t.Context(), "COPY ("+query+") TO "+quoteLiteral(path)+" (FORMAT PARQUET)"); err != nil {
		t.Fatal(err)
	}
	columns, err := s.snapshotColumns(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	d := &domain.Dataset{ID: name, Name: name, SnapshotPath: path}
	for _, c := range columns {
		d.Columns = append(d.Columns, domain.Column{Name: c, Type: domain.ColumnTypeString})
	}
	if err := s.db.QueryRowContext(t.Context(), "SELECT count(*) FROM read_parquet(?)", path).Scan(&d.RowCount); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestEmptiedByRowWithQuotedNames(t *testing.T) {
	s := openTestStore(t)
	before := quotedSnapshot(t, s, "before", `SELECT * FROM (VALUES ('a', 'b'), ('c', 'd')) t("say ""hi""", "it's")`)
	after := quotedSnapshot(t, s, "after", `SELECT * FROM (VALUES (NULL, 'b'), ('c', NULL)) t("say ""hi""", "new "" name")`)

	got, err := s.EmptiedByRow(t.Context(), before.SnapshotPath, after.SnapshotPath, []ColumnPair{
		{Before: `say "hi"`, After: `say "hi"`},
		{Before: `IT'S`, After: `NEW " NAME`}, // DuckDB ignores letter case.
	})
	if err != nil {
		t.Fatal(err)
	}
	if got[`say "hi"`] != 1 || got[`NEW " NAME`] != 1 {
		t.Fatalf("got %v", got)
	}

	for _, pair := range []ColumnPair{{Before: `x" FROM y --`, After: `say "hi"`}, {Before: `it's`, After: "missing"}} {
		if _, err := s.EmptiedByRow(t.Context(), before.SnapshotPath, after.SnapshotPath, []ColumnPair{pair}); err == nil {
			t.Fatalf("%+v: expected an unknown column error", pair)
		}
	}
}

func TestPreviewJoinWithQuotedNames(t *testing.T) {
	s := openTestStore(t)
	left := quotedSnapshot(t, s, "left", `SELECT * FROM (VALUES ('1'), ('2'), ('3')) t("the ""key's"" id")`)
	right := quotedSnapshot(t, s, "right", `SELECT * FROM (VALUES ('1', 'x')) t("the ""key's"" id", "label")`)
	resolve := func(string) (*domain.Dataset, error) { return right, nil }
	spec := domain.TransformSpec{Op: domain.OpJoin, Params: map[string]any{"dataset": "right", "on": []any{`the "key's" id`}}}

	got, err := s.Preview(t.Context(), left, spec, resolve, 10, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if got.Summary.RemovedRows != 2 || got.Summary.AddedRows != 0 {
		t.Fatalf("summary %+v", got.Summary)
	}
}
