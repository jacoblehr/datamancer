package duckdb

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open("")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func writeTempCSV(t *testing.T, content string) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "test_*.csv")
	if err != nil {
		t.Fatalf("create temp csv: %v", err)
	}
	if _, err := f.WriteString(content); err != nil {
		t.Fatalf("write temp csv: %v", err)
	}
	f.Close()
	return f.Name()
}

// TestImportCSVCreatesView verifies that ImportCSV creates a view (not a table)
// and that the view is immediately queryable without materialising the file.
func TestImportCSVCreatesView(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	csvPath := writeTempCSV(t, "id,name,value\n1,alice,100\n2,bob,200\n3,charlie,300\n")

	if err := s.ImportCSV(ctx, csvPath, "test_view"); err != nil {
		t.Fatalf("ImportCSV: %v", err)
	}

	// Verify DESCRIBE works (column schema inference from the view).
	cols, err := s.DescribeTable(ctx, "test_view")
	if err != nil {
		t.Fatalf("DescribeTable: %v", err)
	}
	if len(cols) != 3 {
		t.Fatalf("expected 3 columns, got %d", len(cols))
	}
	names := make([]string, len(cols))
	for i, c := range cols {
		names[i] = c.Name
	}
	if names[0] != "id" || names[1] != "name" || names[2] != "value" {
		t.Fatalf("unexpected column names: %v", names)
	}
}

// TestImportCSVPageRows verifies that paging over a CSV-backed view works
// correctly and returns the right rows and total count.
func TestImportCSVPageRows(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	csvPath := writeTempCSV(t, "id,name\n1,alice\n2,bob\n3,charlie\n4,dave\n5,eve\n")

	if err := s.ImportCSV(ctx, csvPath, "page_test"); err != nil {
		t.Fatalf("ImportCSV: %v", err)
	}

	// First page.
	rows, total, err := s.PageRows(ctx, "page_test", 0, 2)
	if err != nil {
		t.Fatalf("PageRows(0,2): %v", err)
	}
	if total != 5 {
		t.Fatalf("total = %d, want 5", total)
	}
	if len(rows) != 2 {
		t.Fatalf("len(rows) = %d, want 2", len(rows))
	}

	// Second page.
	rows2, total2, err := s.PageRows(ctx, "page_test", 2, 2)
	if err != nil {
		t.Fatalf("PageRows(2,2): %v", err)
	}
	if total2 != 5 {
		t.Fatalf("total2 = %d, want 5", total2)
	}
	if len(rows2) != 2 {
		t.Fatalf("len(rows2) = %d, want 2", len(rows2))
	}
}

// TestDropView verifies that DropView removes the CSV-backed view.
func TestDropView(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	csvPath := writeTempCSV(t, "id\n1\n2\n")

	if err := s.ImportCSV(ctx, csvPath, "drop_test"); err != nil {
		t.Fatalf("ImportCSV: %v", err)
	}

	if err := s.DropView(ctx, "drop_test"); err != nil {
		t.Fatalf("DropView: %v", err)
	}

	// Querying after drop should fail.
	_, _, err := s.PageRows(ctx, "drop_test", 0, 10)
	if err == nil {
		t.Fatal("PageRows after DropView: expected error, got nil")
	}
}

func TestDecimalValuesLoadAsExactText(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	if err := s.ExecSQL(ctx, "CREATE TABLE dec AS SELECT * FROM (VALUES (12.34::DECIMAL(10,2)), (-0.50::DECIMAL(10,2)), (NULL)) v(x)"); err != nil {
		t.Fatal(err)
	}
	ds, err := s.LoadRows(ctx, "dec", 0)
	if err != nil {
		t.Fatal(err)
	}
	var got []any
	for _, row := range ds.Rows {
		got = append(got, row["x"])
	}
	if len(got) != 3 || got[0] != "12.34" || got[1] != "-0.50" || got[2] != nil {
		t.Fatalf("decimal values = %#v, want exact text", got)
	}
}

func TestSnapshotKeeps128BitIntegersExact(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	if err := s.ExecSQL(ctx, `CREATE TABLE wide AS SELECT * FROM (VALUES
		(9007199254740993::HUGEINT, 170141183460469231731687303715884105727::HUGEINT, 18446744073709551615::UHUGEINT),
		(-9223372036854775808::HUGEINT, NULL, 0::UHUGEINT)) v(fits, big, unsigned)`); err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/wide.parquet"
	if err := s.SnapshotParquet(ctx, "wide", path); err != nil {
		t.Fatal(err)
	}
	if err := s.OpenParquetView(ctx, path, "snap"); err != nil {
		t.Fatal(err)
	}
	var fits, big, unsigned, types string
	if err := s.DB().QueryRowContext(ctx, `SELECT fits::VARCHAR, big, unsigned::VARCHAR,
		typeof(fits) || ',' || typeof(big) || ',' || typeof(unsigned) FROM snap LIMIT 1`).Scan(&fits, &big, &unsigned, &types); err != nil {
		t.Fatal(err)
	}
	if fits != "9007199254740993" || big != "170141183460469231731687303715884105727" || unsigned != "18446744073709551615" {
		t.Fatalf("values changed: %s %s %s", fits, big, unsigned)
	}
	if types != "BIGINT,VARCHAR,UBIGINT" {
		t.Fatalf("snapshot types = %s", types)
	}
}

// ImportCSV infers types from every row, like streamed imports: a value past
// DuckDB's sniffing sample keeps its column text instead of failing the import,
// leading zeros and wide identifiers stay text and decimals are exact.
func TestImportCSVInfersTypesFromAllRows(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	var b strings.Builder
	b.WriteString("id,zip,ref,amount\n")
	for i := 1; i < 30000; i++ {
		fmt.Fprintf(&b, "%d,%05d,1234567890123456789%d,%d.25\n", i, i, i%10, i)
	}
	b.WriteString("N/A,99999,12345678901234567890,1.5\n")
	path := writeTempCSV(t, b.String())
	if err := s.ImportCSV(ctx, path, "late"); err != nil {
		t.Fatal(err)
	}
	var types string
	if err := s.DB().QueryRowContext(ctx, `SELECT string_agg(column_type, ',') FROM (DESCRIBE late)`).Scan(&types); err != nil {
		t.Fatal(err)
	}
	if types != "VARCHAR,VARCHAR,VARCHAR,DECIMAL(7,2)" {
		t.Fatalf("types = %s", types)
	}
	var rows int64
	var last string
	if err := s.DB().QueryRowContext(ctx, `SELECT count(*), max(ref) FROM late`).Scan(&rows, &last); err != nil {
		t.Fatal(err)
	}
	if rows != 30000 || last != "12345678901234567899" {
		t.Fatalf("rows %d, max ref %s", rows, last)
	}
}

// DuckDB's CSV reader rejects invalid UTF-8 rather than replacing it, and the
// error says how to fix it.
func TestImportCSVRejectsInvalidUTF8(t *testing.T) {
	s := openTestStore(t)
	path := writeTempCSV(t, "id,name\n1,caf\xe9\n")
	if err := s.ImportCSV(t.Context(), path, "latin1"); err == nil || !strings.Contains(err.Error(), "choose its encoding") {
		t.Fatalf("invalid UTF-8: %v", err)
	}
}

// A step that fills one value and empties another leaves the null count
// unchanged; counting row by row still reports the emptied value.
func TestEmptiedByRowSeesOffsettingChanges(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	before := snapshotOf(t, s, "before_step", `SELECT * FROM (VALUES ('a'), (NULL), ('c')) v(x)`)
	after := snapshotOf(t, s, "after_step", `SELECT * FROM (VALUES (NULL), ('filled'), ('c')) v(x)`)
	_, beforeNulls, _ := s.NullCounts(ctx, before.SnapshotPath, before.Columns)
	_, afterNulls, _ := s.NullCounts(ctx, after.SnapshotPath, after.Columns)
	if beforeNulls["x"] != afterNulls["x"] {
		t.Fatalf("fixture: null counts %d and %d should match", beforeNulls["x"], afterNulls["x"])
	}
	got, err := s.EmptiedByRow(ctx, before.SnapshotPath, after.SnapshotPath, []ColumnPair{{Before: "x", After: "x"}})
	if err != nil || got["x"] != 1 {
		t.Fatalf("emptied = %v, %v; want x: 1", got, err)
	}
}
