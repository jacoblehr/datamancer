package exporter

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"datamancer/src/backend/domain"
)

// fakeRows yields n integer rows, then optionally fails.
type fakeRows struct {
	n, i    int
	failErr error
}

func (r *fakeRows) Next() bool {
	if r.i >= r.n {
		return false
	}
	r.i++
	return true
}

func (r *fakeRows) Scan(dest ...any) error {
	*(dest[0].(*any)) = int64(r.i)
	*(dest[1].(*any)) = "row"
	return nil
}

func (r *fakeRows) Err() error { return r.failErr }

var testColumns = []domain.Column{{Name: "id", Type: domain.ColumnTypeInteger}, {Name: "label", Type: domain.ColumnTypeString}}

func openSQLite(t *testing.T) (*sql.DB, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "out.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() }) //nolint:errcheck
	return db, path
}

func countRows(t *testing.T, db *sql.DB, table string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM "` + table + `"`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestReplaceSQLTableBatchesAllRows(t *testing.T) {
	db, _ := openSQLite(t)
	// 450 rows per batch for two columns: two full batches and a remainder.
	const n = 1003
	if err := writeSQLTable(context.Background(), db, "out", domain.ExportModeReplace, nil, testColumns, &fakeRows{n: n}); err != nil {
		t.Fatal(err)
	}
	if got := countRows(t, db, "out"); got != n {
		t.Fatalf("rows = %d, want %d", got, n)
	}
	var sum int
	if err := db.QueryRow(`SELECT SUM(id) FROM out`).Scan(&sum); err != nil || sum != n*(n+1)/2 {
		t.Fatalf("sum = %d (%v)", sum, err)
	}
}

func TestReplaceSQLTableFailureKeepsPreviousTable(t *testing.T) {
	db, _ := openSQLite(t)
	if err := writeSQLTable(context.Background(), db, "out", domain.ExportModeReplace, nil, testColumns, &fakeRows{n: 7}); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("snapshot read failed")
	err := writeSQLTable(context.Background(), db, "out", domain.ExportModeReplace, nil, testColumns, &fakeRows{n: 2000, failErr: boom})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if got := countRows(t, db, "out"); got != 7 {
		t.Fatalf("previous table has %d rows, want 7", got)
	}
}

func TestValuesClause(t *testing.T) {
	if got := valuesClause(2, 2); got != "(?, ?), (?, ?)" {
		t.Fatalf("got %q", got)
	}
}

// sliceRows yields fixed rows.
type sliceRows struct {
	rows [][]any
	i    int
}

func (r *sliceRows) Next() bool { r.i++; return r.i <= len(r.rows) }
func (r *sliceRows) Scan(dest ...any) error {
	for i, v := range r.rows[r.i-1] {
		*(dest[i].(*any)) = v
	}
	return nil
}
func (r *sliceRows) Err() error { return nil }

func TestAppendAndUpsertSQLTable(t *testing.T) {
	db, _ := openSQLite(t)
	ctx := context.Background()
	write := func(mode string, keys []string, rows ...[]any) error {
		return writeSQLTable(ctx, db, "out", mode, keys, testColumns, &sliceRows{rows: rows})
	}
	if err := write(domain.ExportModeAppend, nil, []any{int64(1), "a"}, []any{int64(2), "b"}); err != nil {
		t.Fatal(err) // append creates a missing table
	}
	if err := write(domain.ExportModeAppend, nil, []any{int64(3), "c"}); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, db, "out"); n != 3 {
		t.Fatalf("append: %d rows", n)
	}
	if err := write(domain.ExportModeUpsert, []string{"id"}, []any{int64(2), "B"}, []any{int64(4), "d"}); err != nil {
		t.Fatal(err)
	}
	var labels string
	if err := db.QueryRow(`SELECT group_concat(label, '') FROM (SELECT label FROM out ORDER BY id)`).Scan(&labels); err != nil {
		t.Fatal(err)
	}
	if labels != "aBcd" {
		t.Fatalf("upsert: labels %q", labels)
	}

	// An existing table missing an exported column is refused, unchanged.
	if _, err := db.Exec(`CREATE TABLE narrow (id BIGINT)`); err != nil {
		t.Fatal(err)
	}
	if err := writeSQLTable(ctx, db, "narrow", domain.ExportModeAppend, nil, testColumns, &sliceRows{rows: [][]any{{int64(1), "x"}}}); err == nil {
		t.Fatal("append to a table without the label column was accepted")
	}
	// A table that already repeats the key cannot be upserted.
	if _, err := db.Exec(`CREATE TABLE dup (id BIGINT, label TEXT); INSERT INTO dup VALUES (1, 'a'), (1, 'b')`); err != nil {
		t.Fatal(err)
	}
	if err := writeSQLTable(ctx, db, "dup", domain.ExportModeUpsert, []string{"id"}, testColumns, &sliceRows{rows: [][]any{{int64(1), "x"}}}); err == nil {
		t.Fatal("upsert into a table with repeated keys was accepted")
	}
	if n := countRows(t, db, "dup"); n != 2 {
		t.Fatalf("failed upsert changed the table: %d rows", n)
	}
}

func TestExportModeValidation(t *testing.T) {
	sqlite := domain.DatasetSource{Type: domain.DatasetSourceSQLite, Table: "t"}
	for name, target := range map[string]domain.DatasetSource{
		"unknown mode":     {Type: sqlite.Type, Table: "t", Mode: "merge"},
		"upsert no keys":   {Type: sqlite.Type, Table: "t", Mode: domain.ExportModeUpsert},
		"upsert bad key":   {Type: sqlite.Type, Table: "t", Mode: domain.ExportModeUpsert, Keys: []string{"nope"}},
		"keys on replace":  {Type: sqlite.Type, Table: "t", Keys: []string{"id"}},
		"append to duckdb": {Type: domain.DatasetSourceParquet, Table: "t", Mode: domain.ExportModeAppend},
	} {
		if _, err := ExportMode(target, testColumns); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if mode, err := ExportMode(sqlite, testColumns); err != nil || mode != domain.ExportModeReplace {
		t.Errorf("default mode: %q %v", mode, err)
	}
}

// Dates, times and timestamps keep distinct declared types and ISO text;
// decimals keep their declared precision.
func TestSQLiteExportTypes(t *testing.T) {
	db, _ := openSQLite(t)
	columns := []domain.Column{
		{Name: "day", Type: domain.ColumnTypeDate, DBType: "DATE"},
		{Name: "at", Type: domain.ColumnTypeDate, DBType: "TIMESTAMP"},
		{Name: "clock", Type: domain.ColumnTypeDate, DBType: "TIME"},
		{Name: "amount", Type: domain.ColumnTypeFloat, DBType: "DECIMAL(10,2)"},
		{Name: "odd", Type: domain.ColumnTypeFloat, DBType: "DECIMAL(10,2); DROP TABLE x"},
	}
	stamp := time.Date(2024, 1, 31, 14, 30, 0, 0, time.UTC)
	row := []any{time.Date(2024, 1, 31, 0, 0, 0, 0, time.UTC), stamp, time.Date(1, 1, 1, 8, 15, 0, 0, time.UTC), "10.50", 1.5}
	if err := writeSQLTable(context.Background(), db, "typed", domain.ExportModeReplace, nil, columns, &sliceRows{rows: [][]any{row}}); err != nil {
		t.Fatal(err)
	}
	var types, values string
	if err := db.QueryRow(`SELECT group_concat(type, ',') FROM pragma_table_info('typed')`).Scan(&types); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT day || '|' || at || '|' || clock FROM typed`).Scan(&values); err != nil {
		t.Fatal(err)
	}
	if types != "DATE,TIMESTAMP,TIME,DECIMAL(10,2),DOUBLE" || values != "2024-01-31|2024-01-31 14:30:00|08:15:00" {
		t.Fatalf("types %s values %s", types, values)
	}
}
