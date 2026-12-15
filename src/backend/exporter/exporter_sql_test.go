package exporter

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"refinery/src/backend/domain"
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
	if err := replaceSQLTable(context.Background(), db, "out", testColumns, &fakeRows{n: n}); err != nil {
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
	if err := replaceSQLTable(context.Background(), db, "out", testColumns, &fakeRows{n: 7}); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("snapshot read failed")
	err := replaceSQLTable(context.Background(), db, "out", testColumns, &fakeRows{n: 2000, failErr: boom})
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
