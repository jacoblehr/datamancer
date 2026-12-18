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

func TestRunHistoryCursorUsesIndex(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "metadata.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	start := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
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
