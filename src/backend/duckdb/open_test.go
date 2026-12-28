package duckdb

import (
	"context"
	"database/sql"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func assertAutoloadOff(t *testing.T, db *sql.DB) {
	t.Helper()
	// A second connection shows the settings are not local to the first.
	db.SetMaxOpenConns(2)
	for range 2 {
		conn, err := db.Conn(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		var install, load bool
		if err := conn.QueryRowContext(context.Background(),
			"SELECT current_setting('autoinstall_known_extensions'), current_setting('autoload_known_extensions')",
		).Scan(&install, &load); err != nil {
			t.Fatal(err)
		}
		if install || load {
			t.Fatalf("autoinstall = %v, autoload = %v; want both false", install, load)
		}
	}
}

func TestOpenDisablesExtensionAutoload(t *testing.T) {
	for name, path := range map[string]string{"memory": "", "file": filepath.Join(t.TempDir(), "x.duckdb")} {
		t.Run(name, func(t *testing.T) {
			db, err := OpenDB(path)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { db.Close() })
			assertAutoloadOff(t, db)
		})
	}
	t.Run("engine", func(t *testing.T) {
		store, err := OpenIn("", t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { store.Close() })
		assertAutoloadOff(t, store.DB())
	})
}

// A direct sql.Open would get DuckDB's defaults, which autoload.
func TestEveryDuckDBOpenUsesOpenDB(t *testing.T) {
	var opens []string
	err := filepath.WalkDir("..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := string(source)
		for range strings.Count(text, `sql.Open("duckdb"`) + strings.Count(text, "NewConnector(") -
			strings.Count(text, "sqlite.NewConnector(") {
			opens = append(opens, filepath.ToSlash(path))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(opens, ", "); got != "../duckdb/open.go" {
		t.Fatalf("DuckDB is opened in %s; use duckdb.OpenDB", got)
	}
}
