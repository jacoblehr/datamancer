package exporter

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"refinery/src/backend/sqlident"
	"strings"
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
	if err := replaceSQLTable(context.Background(), db, domain.DatasetSourceSQLite, "out", testColumns, &fakeRows{n: n}); err != nil {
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
	if err := replaceSQLTable(context.Background(), db, domain.DatasetSourceSQLite, "out", testColumns, &fakeRows{n: 7}); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("snapshot read failed")
	err := replaceSQLTable(context.Background(), db, domain.DatasetSourceSQLite, "out", testColumns, &fakeRows{n: 2000, failErr: boom})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if got := countRows(t, db, "out"); got != 7 {
		t.Fatalf("previous table has %d rows, want 7", got)
	}
}

func TestValuesClausePostgresNumbering(t *testing.T) {
	if got := valuesClause(domain.DatasetSourcePostgres, 2, 2); got != "($1, $2), ($3, $4)" {
		t.Fatalf("got %q", got)
	}
	if got := valuesClause(domain.DatasetSourceMySQL, 1, 3); got != "(?, ?, ?)" {
		t.Fatalf("got %q", got)
	}
}

// The server-database tests need disposable databases; `make test-db` starts
// them with compose.test.yaml and sets these variables.
func TestMySQLReplaceIsAtomic(t *testing.T) {
	testServerReplace(t, "REFINERY_TEST_MYSQL_DSN", "mysql", domain.DatasetSourceMySQL,
		"table_schema = DATABASE()", "refinery_export_test")
}

func TestMySQLReplaceLongMultibyteIdentifier(t *testing.T) {
	// The byte-40 boundary falls inside a rune; temp identifiers must be
	// truncated by characters, not bytes.
	testServerReplace(t, "REFINERY_TEST_MYSQL_DSN", "mysql", domain.DatasetSourceMySQL,
		"table_schema = DATABASE()", "refinery_"+strings.Repeat("場", 32))
}

func TestPostgresReplaceIsAtomic(t *testing.T) {
	testServerReplace(t, "REFINERY_TEST_POSTGRES_DSN", "pgx", domain.DatasetSourcePostgres,
		"table_schema = current_schema()", "refinery_export_test")
}

func testServerReplace(t *testing.T, env, driver string, kind domain.DatasetSourceKind, schemaFilter, table string) {
	t.Helper()
	dsn := os.Getenv(env)
	if dsn == "" {
		t.Skip(env + " not set; run `make test-db`")
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close() //nolint:errcheck
	ctx := context.Background()
	quoted := sqlident.Quote(table, sqlident.QuoteChar(kind))
	drop := "DROP TABLE IF EXISTS " + quoted
	if _, err := db.ExecContext(ctx, drop); err != nil {
		t.Fatal(err)
	}
	defer db.ExecContext(ctx, drop) //nolint:errcheck
	count := func() int {
		t.Helper()
		var n int
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+quoted).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// Create, then fail part-way through a replacement.
	if err := replaceSQLTable(ctx, db, kind, table, testColumns, &fakeRows{n: 7}); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("snapshot read failed")
	if err := replaceSQLTable(ctx, db, kind, table, testColumns, &fakeRows{n: 2000, failErr: boom}); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if n := count(); n != 7 {
		t.Fatalf("previous table has %d rows, want 7", n)
	}
	var leftovers int
	base := []rune(table)
	prefix := string(base[:min(len(base), 40)]) + "__refinery_"
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.tables WHERE "+schemaFilter+
		" AND LEFT(table_name, "+placeholder(kind, 1)+") = "+placeholder(kind, 2), len([]rune(prefix)), prefix).Scan(&leftovers); err != nil {
		t.Fatal(err)
	}
	if leftovers != 0 {
		t.Fatalf("%d staging tables left behind", leftovers)
	}

	// A successful replacement swaps in every batched row.
	if err := replaceSQLTable(ctx, db, kind, table, testColumns, &fakeRows{n: 1003}); err != nil {
		t.Fatal(err)
	}
	if n := count(); n != 1003 {
		t.Fatalf("replaced table has %d rows, want 1003", n)
	}
}
