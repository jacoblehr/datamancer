package store
// Package store persists workflow and run metadata to SQLite.
package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"refinery/src/backend/domain"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

// Store is a SQLite-backed metadata store.
type Store struct {
	db *sql.DB
}

// Open opens (or creates) the SQLite database at dbPath.
func Open(dbPath string) (*Store, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("store: open %q: %w", dbPath, err)
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("store: migrate: %w", err)
	}
	return s, nil
}

// Close shuts down the database connection.
func (s *Store) Close() error { return s.db.Close() }

// migrate creates tables if they don't exist.
func (s *Store) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS workflows (
			id         TEXT PRIMARY KEY,
			name       TEXT NOT NULL,
			version    INTEGER NOT NULL DEFAULT 1,
			data       TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS runs (
			id          TEXT PRIMARY KEY,
			workflow_id TEXT NOT NULL,
			status      TEXT NOT NULL,
			data        TEXT NOT NULL,
			started_at  TEXT NOT NULL,
			finished_at TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS profiles (
			id         TEXT PRIMARY KEY,
			dataset_id TEXT NOT NULL,
			data       TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_runs_workflow ON runs(workflow_id)`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("migrate stmt: %w", err)
		}
	}
	return nil
}

// ── Workflows ─────────────────────────────────────────────────────────────────

// SaveWorkflow inserts or updates a workflow.
func (s *Store) SaveWorkflow(wf *domain.Workflow) error {
	if wf.ID == "" {
		wf.ID = uuid.New().String()
	}
	now := time.Now()
	if wf.CreatedAt.IsZero() {
		wf.CreatedAt = now
	}
	wf.UpdatedAt = now

	data, err := json.Marshal(wf)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`
		INSERT INTO workflows (id, name, version, data, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name=excluded.name,
			version=excluded.version,
			data=excluded.data,
			updated_at=excluded.updated_at`,
		wf.ID, wf.Name, wf.Version, string(data),
		wf.CreatedAt.Format(time.RFC3339), wf.UpdatedAt.Format(time.RFC3339),
	)
	return err
}

// GetWorkflow returns a workflow by ID.
func (s *Store) GetWorkflow(id string) (*domain.Workflow, error) {
	row := s.db.QueryRow(`SELECT data FROM workflows WHERE id = ?`, id)
	var data string
	if err := row.Scan(&data); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("store: workflow %q not found", id)
		}
		return nil, err
	}
	var wf domain.Workflow
	return &wf, json.Unmarshal([]byte(data), &wf)
}

// ListWorkflows returns all workflows ordered by updated_at descending.
func (s *Store) ListWorkflows() ([]*domain.Workflow, error) {
	rows, err := s.db.Query(`SELECT data FROM workflows ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []*domain.Workflow
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var wf domain.Workflow
		if err := json.Unmarshal([]byte(data), &wf); err != nil {
			return nil, err
		}
		result = append(result, &wf)
	}
	return result, rows.Err()
}

// DeleteWorkflow removes a workflow and its associated runs.
func (s *Store) DeleteWorkflow(id string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM runs WHERE workflow_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM workflows WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// ── Runs ──────────────────────────────────────────────────────────────────────

// SaveRun inserts or updates a run record.
func (s *Store) SaveRun(run *domain.Run) error {
	if run.ID == "" {
		run.ID = uuid.New().String()
	}
	data, err := json.Marshal(run)
	if err != nil {
		return err
	}
	finishedAt := ""
	if run.FinishedAt != nil {
		finishedAt = run.FinishedAt.Format(time.RFC3339)
	}
	_, err = s.db.Exec(`
		INSERT INTO runs (id, workflow_id, status, data, started_at, finished_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			status=excluded.status,
			data=excluded.data,
			finished_at=excluded.finished_at`,
		run.ID, run.WorkflowID, string(run.Status), string(data),
		run.StartedAt.Format(time.RFC3339), finishedAt,
	)
	return err
}

// GetRun returns a run by ID.
func (s *Store) GetRun(id string) (*domain.Run, error) {
	row := s.db.QueryRow(`SELECT data FROM runs WHERE id = ?`, id)
	var data string
	if err := row.Scan(&data); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("store: run %q not found", id)
		}
		return nil, err
	}
	var run domain.Run
	return &run, json.Unmarshal([]byte(data), &run)
}

// ListRuns returns all runs for a workflow, newest first.
func (s *Store) ListRuns(workflowID string) ([]*domain.Run, error) {
	rows, err := s.db.Query(
		`SELECT data FROM runs WHERE workflow_id = ? ORDER BY started_at DESC`, workflowID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []*domain.Run
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var run domain.Run
		if err := json.Unmarshal([]byte(data), &run); err != nil {
			return nil, err
		}
		result = append(result, &run)
	}
	return result, rows.Err()
}

// ── Profiles ──────────────────────────────────────────────────────────────────

// SaveProfile stores a dataset profile.
func (s *Store) SaveProfile(p *domain.Profile) error {
	id := uuid.New().String()
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		`INSERT OR REPLACE INTO profiles (id, dataset_id, data, created_at) VALUES (?, ?, ?, ?)`,
		id, p.DatasetID, string(data), time.Now().Format(time.RFC3339),
	)
	return err
}

// GetProfile returns the most recent profile for a dataset.
func (s *Store) GetProfile(datasetID string) (*domain.Profile, error) {
	row := s.db.QueryRow(
		`SELECT data FROM profiles WHERE dataset_id = ? ORDER BY created_at DESC LIMIT 1`,
		datasetID,
	)
	var data string
	if err := row.Scan(&data); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("store: no profile for dataset %q", datasetID)
		}
		return nil, err
	}
	var p domain.Profile
	return &p, json.Unmarshal([]byte(data), &p)
}
