package importer

import (
	"context"
	"database/sql"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"datamancer/src/backend/domain"

	_ "modernc.org/sqlite"
)

func sqliteFixture(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "source.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE people (id INTEGER, name TEXT); INSERT INTO people VALUES (1, 'Ada'), (2, 'Grace')`); err != nil {
		t.Fatal(err)
	}
	return path
}

func readAll(t *testing.T, source domain.DatasetSource) (int, error) {
	t.Helper()
	stream, err := OpenStream(context.Background(), source)
	if err != nil {
		return 0, err
	}
	defer stream.Close()
	n := 0
	for {
		if _, err := stream.Next(); err == io.EOF {
			return n, nil
		} else if err != nil {
			return n, err
		}
		n++
	}
}

func TestSQLiteImportIsReadOnly(t *testing.T) {
	path := sqliteFixture(t)
	if n, err := readAll(t, domain.DatasetSource{Type: domain.DatasetSourceSQLite, FilePath: path, Table: "people"}); err != nil || n != 2 {
		t.Fatalf("table import = %d rows, %v", n, err)
	}
	if n, err := readAll(t, domain.DatasetSource{Type: domain.DatasetSourceSQLite, FilePath: path,
		Query: "WITH RECURSIVE c(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM c WHERE x < 3) SELECT x FROM c"}); err != nil || n != 3 {
		t.Fatalf("recursive select = %d rows, %v", n, err)
	}
	other := filepath.Join(t.TempDir(), "other.db")
	for name, query := range map[string]string{
		"attach":     "SELECT * FROM people; ATTACH DATABASE '" + other + "' AS x",
		"pragma":     "SELECT * FROM pragma_table_info('people')",
		"extension":  "SELECT load_extension('x')",
		"write":      "SELECT 1; DELETE FROM people",
		"temp write": "SELECT 1; CREATE TEMP TABLE t(x)",
	} {
		if _, err := readAll(t, domain.DatasetSource{Type: domain.DatasetSourceSQLite, FilePath: path, Query: query}); err == nil {
			t.Errorf("%s: query was allowed", name)
		}
	}
	if _, err := os.Stat(other); !os.IsNotExist(err) {
		t.Fatalf("query created another database: %v", err)
	}
	if n, err := readAll(t, domain.DatasetSource{Type: domain.DatasetSourceSQLite, FilePath: path, Table: "people"}); err != nil || n != 2 {
		t.Fatalf("source changed: %d rows, %v", n, err)
	}
}

func TestSQLiteImportRejectsConnectionOptions(t *testing.T) {
	path := sqliteFixture(t)
	for _, dsn := range []string{
		"file:" + path + "?_pragma=writable_schema(1)",
		"file:" + path + "?mode=rwc",
		"file://example.com/" + path,
		":memory:",
	} {
		if _, err := sqliteImportURI(domain.DatasetSource{Type: domain.DatasetSourceSQLite, DSN: dsn}); err == nil {
			t.Errorf("%q accepted", dsn)
		}
	}
	uri, err := sqliteImportURI(domain.DatasetSource{Type: domain.DatasetSourceSQLite, DSN: "file:" + path + "?mode=ro"})
	if err != nil || !strings.Contains(uri, "mode=ro") || !strings.Contains(uri, "trusted_schema") {
		t.Fatalf("uri = %q, %v", uri, err)
	}
}
