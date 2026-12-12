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

func TestOpenUpgradesVersion1(t *testing.T) {
	path := filepath.Join(t.TempDir(), "metadata.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	// The version 1 schema: everything except the tables added since.
	for _, stmt := range schema {
		if stmt == workflowVersionsTable || stmt == automationsTable || stmt == automationJobsTable || stmt == automationJobsActivityIndex || stmt == reportTemplatesTable {
			continue
		}
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO workflows (id, name, version, data, created_at, updated_at)
		VALUES ('wf', 'Old', 4, '{"id":"wf","name":"Old","version":4,"steps":[{"id":"s"}]}', '2025-01-01T00:00:00.000000000Z', '2025-01-02T00:00:00.000000000Z')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA user_version = 1`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open version 1 database: %v", err)
	}
	defer s.Close()
	var version int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != SchemaVersion {
		t.Fatalf("user_version = %d (%v), want %d", version, err, SchemaVersion)
	}
	versions, err := s.ListWorkflowVersions("wf")
	if err != nil || len(versions) != 1 || versions[0].Version != 4 || versions[0].StepCount != 1 {
		t.Fatalf("versions after upgrade = %+v, %v", versions, err)
	}
}
