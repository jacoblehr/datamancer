package store

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
)

func TestSchemaVersionStamp(t *testing.T) {
	path := filepath.Join(t.TempDir(), "metadata.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	var version int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != SchemaVersion {
		t.Fatalf("user_version = %d, want SchemaVersion %d", version, SchemaVersion)
	}
	s.Close()
	// Reopening a database of this version succeeds.
	s, err = Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	s.Close()
}

func TestOpenRefusesOtherSchemaVersions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "metadata.db")
	// A pre-versioning database: tables present, user_version 0.
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE nodes (id TEXT PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if _, err := Open(path); !errors.Is(err, ErrUnsupportedSchema) {
		t.Fatalf("Open old database: err = %v, want ErrUnsupportedSchema", err)
	}
}
