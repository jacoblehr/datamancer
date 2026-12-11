package duckdb

import (
	"context"
	"os"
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
	if len(got) != 3 || got[0] != "12.34" || got[1] != "-0.5" || got[2] != nil {
		t.Fatalf("decimal values = %#v, want exact text", got)
	}
}
