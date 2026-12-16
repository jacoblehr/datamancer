package store

import (
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"datamancer/src/backend/domain"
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
		if stmt == runHistoryIndex {
			stmt = `CREATE INDEX idx_runs_workflow ON runs(workflow_id)`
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
	if wf, err := s.GetWorkflow("wf"); err != nil || wf.Version != 4 || len(wf.Steps) != 1 {
		t.Fatalf("workflow after upgrade = %+v, %v", wf, err)
	}
	var tables int
	if err := s.db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE name IN ('workflow_versions', 'report_templates')`).Scan(&tables); err != nil || tables != 0 {
		t.Fatalf("retired tables remain after upgrade: %d (%v)", tables, err)
	}
}

func TestRunHistoryIndexAfterUpgrade(t *testing.T) {
	path := filepath.Join(t.TempDir(), "metadata.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	start := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	assertRunCursorPlan(t, s, start)

	// Version 3 differs only in its run-history index.
	if _, err := s.db.Exec(`DROP INDEX idx_runs_workflow_started;
		CREATE INDEX idx_runs_workflow ON runs(workflow_id);
		PRAGMA user_version = 3;`); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"anchor", "older-at-same-time"} {
		if err := s.SaveRun(&domain.Run{ID: id, WorkflowID: "wf", StartedAt: start}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	upgraded, err := Open(path)
	if err != nil {
		t.Fatalf("Open version 3 database: %v", err)
	}
	defer upgraded.Close()
	var oldIndexes int
	if err := upgraded.db.QueryRow(`SELECT COUNT(*) FROM sqlite_schema WHERE name = 'idx_runs_workflow'`).Scan(&oldIndexes); err != nil || oldIndexes != 0 {
		t.Fatalf("old index count = %d, err = %v", oldIndexes, err)
	}
	assertRunCursorPlan(t, upgraded, start)
	runs, err := upgraded.ListRunPage(t.Context(), "wf", RunPage{Before: "anchor", Limit: 2})
	if err != nil || len(runs) != 1 || runs[0].ID != "older-at-same-time" {
		t.Fatalf("upgraded history = %+v, err = %v", runs, err)
	}
}

func assertRunCursorPlan(t *testing.T, s *Store, start time.Time) {
	t.Helper()
	rows, err := s.db.Query(`EXPLAIN QUERY PLAN `+runCursorQuery, "wf", "", "", sortable(start), sortable(start), 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	detail := strings.Join(plan, "\n")
	if !strings.Contains(detail, "idx_runs_workflow_started") || !strings.Contains(detail, "started_at<") || strings.Contains(detail, "TEMP B-TREE") {
		t.Fatalf("want an indexed cursor seek without a sort, got:\n%s", detail)
	}
}
