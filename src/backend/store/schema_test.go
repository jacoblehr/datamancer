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
	// A database from another version: tables present, user_version 0.
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE nodes (id TEXT PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if _, err := Open(path); !errors.Is(err, ErrUnsupportedSchema) {
		t.Fatalf("Open other-version database: err = %v, want ErrUnsupportedSchema", err)
	}
}

func TestOpenUpgradesThePreviousSchemaVersion(t *testing.T) {
	if SchemaVersion != 7 {
		t.Fatal("this test covers the 6 to 7 upgrade; replace it with one for the new upgradeFromPrevious")
	}
	path := filepath.Join(t.TempDir(), "metadata.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	legacy := map[string]string{
		"published": `{"id":"published","workflowId":"wf","artifacts":[{"type":"table","meta":{"datasetId":"out-1"}}]}`,
		"failed":    `{"id":"failed","workflowId":"wf"}`,
	}
	for id, data := range legacy {
		if _, err := s.db.Exec(`INSERT INTO runs (id, workflow_id, status, data, started_at) VALUES (?, 'wf', 'succeeded', ?, '')`, id, data); err != nil {
			t.Fatal(err)
		}
	}
	for _, stmt := range []string{
		`CREATE TABLE execution_events (id TEXT PRIMARY KEY, run_id TEXT NOT NULL, type TEXT NOT NULL, payload TEXT NOT NULL, created_at TEXT NOT NULL)`,
		`PRAGMA user_version = 6`,
	} {
		if _, err := s.db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()

	s, err = Open(path)
	if err != nil {
		t.Fatalf("upgrade: %v", err)
	}
	defer s.Close()
	for id, want := range map[string]string{"published": "out-1", "failed": ""} {
		run, err := s.GetRun(id)
		if err != nil || run.OutputDatasetID != want {
			t.Fatalf("%s: output = %q, err = %v; want %q", id, run.OutputDatasetID, err, want)
		}
	}
	var data string
	if err := s.db.QueryRow(`SELECT data FROM runs WHERE id = 'published'`).Scan(&data); err != nil || strings.Contains(data, "artifacts") {
		t.Fatalf("legacy field kept: %s, %v", data, err)
	}
	var events int
	if err := s.db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE name = 'execution_events'`).Scan(&events); err != nil || events != 0 {
		t.Fatalf("execution_events kept: %d, %v", events, err)
	}
}

func TestRunHistoryCursorUsesIndex(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "metadata.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	start := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := s.SaveWorkflow(&domain.Workflow{ID: "wf", Name: "wf"}); err != nil {
		t.Fatal(err)
	}
	assertRunCursorPlan(t, s, start)
	for _, id := range []string{"anchor", "older-at-same-time"} {
		if err := s.SaveRun(&domain.Run{ID: id, WorkflowID: "wf", StartedAt: start}); err != nil {
			t.Fatal(err)
		}
	}
	runs, err := s.ListRunPage(t.Context(), "wf", RunPage{Before: "anchor", Limit: 2})
	if err != nil || len(runs) != 1 || runs[0].ID != "older-at-same-time" {
		t.Fatalf("history = %+v, err = %v", runs, err)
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
