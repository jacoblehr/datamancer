// Package store persists workflow and run metadata to SQLite.
package store

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"refinery/src/backend/domain"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

var ErrDatasetNotFound = errors.New("dataset not found")

// Store is a SQLite-backed metadata store.
type Store struct {
	db     *sql.DB
	dbPath string
}

// Open opens (or creates) the SQLite database at dbPath.
func Open(dbPath string) (*Store, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("store: open %q: %w", dbPath, err)
	}
	// SQLite permits one writer at a time. Serialize this process's metadata
	// operations instead of racing scheduler/event writes across connections.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if _, err := db.Exec(`PRAGMA busy_timeout = 5000`); err != nil {
		db.Close()
		return nil, fmt.Errorf("store: configure busy timeout: %w", err)
	}
	if _, err := db.Exec(`PRAGMA journal_mode = WAL`); err != nil {
		db.Close()
		return nil, fmt.Errorf("store: configure WAL: %w", err)
	}
	s := &Store{db: db, dbPath: dbPath}
	if err := s.initSchema(); err != nil {
		db.Close()
		return nil, fmt.Errorf("store: %w", err)
	}
	return s, nil
}

// Close shuts down the database connection.
func (s *Store) Close() error { return s.db.Close() }

// DatasetSnapshotPath returns a private snapshot location beside the metadata DB.
// Hashing IDs keeps caller-supplied dataset IDs out of filesystem paths.
func (s *Store) DatasetSnapshotPath(id string) string {
	return filepath.Join(filepath.Dir(s.dbPath), "datasets", fmt.Sprintf("%x.parquet", sha256.Sum256([]byte(id))))
}

// SchemaVersion identifies the metadata schema. There are no migrations:
// databases from other versions are refused rather than partially read.
const SchemaVersion = 1

// ErrUnsupportedSchema means the data directory was written by a different
// Refinery version.
var ErrUnsupportedSchema = errors.New("unsupported metadata schema")

var schema = []string{
	`CREATE TABLE projects (
		id         TEXT PRIMARY KEY,
		name       TEXT NOT NULL,
		directory  TEXT NOT NULL UNIQUE,
		data       TEXT NOT NULL,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE workflows (
		id         TEXT PRIMARY KEY,
		project_id TEXT,
		name       TEXT NOT NULL,
		version    INTEGER NOT NULL DEFAULT 1,
		data       TEXT NOT NULL,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE runs (
		id          TEXT PRIMARY KEY,
		workflow_id TEXT NOT NULL,
		status      TEXT NOT NULL,
		data        TEXT NOT NULL,
		started_at  TEXT NOT NULL,
		finished_at TEXT
	)`,
	`CREATE TABLE execution_events (
		id         TEXT PRIMARY KEY,
		run_id     TEXT NOT NULL,
		type       TEXT NOT NULL,
		payload    TEXT NOT NULL,
		created_at TEXT NOT NULL
	)`,
	`CREATE TABLE profiles (
		id         TEXT PRIMARY KEY,
		dataset_id TEXT NOT NULL,
		data       TEXT NOT NULL,
		created_at TEXT NOT NULL
	)`,
	`CREATE TABLE datasets (
		id         TEXT PRIMARY KEY,
		project_id TEXT,
		name       TEXT NOT NULL,
		data       TEXT NOT NULL,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE INDEX idx_datasets_project ON datasets(project_id)`,
	`CREATE INDEX idx_workflows_project ON workflows(project_id)`,
	`CREATE INDEX idx_runs_workflow ON runs(workflow_id)`,
	`CREATE INDEX idx_events_run ON execution_events(run_id)`,
}

// initSchema creates the schema in an empty database, or verifies that an
// existing one was created with SchemaVersion.
func (s *Store) initSchema() error {
	var version, tables int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if err := s.db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'table'`).Scan(&tables); err != nil {
		return fmt.Errorf("inspect schema: %w", err)
	}
	if tables > 0 {
		if version != SchemaVersion {
			return fmt.Errorf("%w: %s has version %d, this build uses %d; move the data directory aside to start fresh",
				ErrUnsupportedSchema, s.dbPath, version, SchemaVersion)
		}
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	for _, stmt := range schema {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("create schema: %w", err)
		}
	}
	// PRAGMA takes no bind parameters; TestSchemaVersionStamp keeps this
	// literal equal to SchemaVersion.
	if _, err := tx.Exec(`PRAGMA user_version = 1`); err != nil {
		return fmt.Errorf("stamp schema version: %w", err)
	}
	return tx.Commit()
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
	projectID := sql.NullString{String: wf.ProjectID, Valid: wf.ProjectID != ""}
	_, err = s.db.Exec(`
		INSERT INTO workflows (id, project_id, name, version, data, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			project_id=excluded.project_id,
			name=excluded.name,
			version=excluded.version,
			data=excluded.data,
			updated_at=excluded.updated_at`,
		wf.ID, projectID, wf.Name, wf.Version, string(data),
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

	var result []*domain.Workflow = make([]*domain.Workflow, 0)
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

// ListWorkflowsByProject returns all workflows for a given project, newest first.
func (s *Store) ListWorkflowsByProject(projectID string) ([]*domain.Workflow, error) {
	rows, err := s.db.Query(
		`SELECT data FROM workflows WHERE project_id = ? ORDER BY updated_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]*domain.Workflow, 0)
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

// DeleteWorkflow removes a workflow with its runs and their execution events.
func (s *Store) DeleteWorkflow(id string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if _, err := tx.Exec(
		`DELETE FROM execution_events WHERE run_id IN (SELECT id FROM runs WHERE workflow_id = ?)`, id); err != nil {
		return err
	}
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

	result := make([]*domain.Run, 0)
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

// ── Datasets ──────────────────────────────────────────────────────────────────

// SaveDataset persists metadata and materialized rows. Disk-backed CSV imports
// store a private snapshot path instead of embedding their rows in SQLite.
func (s *Store) SaveDataset(ds *domain.Dataset) error {
	now := time.Now()
	if ds.CreatedAt.IsZero() {
		ds.CreatedAt = now
	}
	data, err := json.Marshal(ds)
	if err != nil {
		return err
	}
	projectID := sql.NullString{String: ds.ProjectID, Valid: ds.ProjectID != ""}
	_, err = s.db.Exec(`
		INSERT INTO datasets (id, project_id, name, data, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			project_id=excluded.project_id,
			name=excluded.name,
			data=excluded.data,
			updated_at=excluded.updated_at`,
		ds.ID, projectID, ds.Name, string(data),
		ds.CreatedAt.Format(time.RFC3339), now.Format(time.RFC3339),
	)
	return err
}

// GetDataset returns a dataset by ID. Materialized datasets include their rows;
// DuckDB-backed imports contain metadata and a snapshot path instead.
func (s *Store) GetDataset(id string) (*domain.Dataset, error) {
	row := s.db.QueryRow(`SELECT data FROM datasets WHERE id = ?`, id)
	var data string
	if err := row.Scan(&data); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("%w: %q", ErrDatasetNotFound, id)
		}
		return nil, err
	}
	var ds domain.Dataset
	decoder := json.NewDecoder(strings.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&ds); err != nil {
		return nil, err
	}
	for _, row := range ds.Rows {
		for name, value := range row {
			row[name] = restoreJSONNumbers(value)
		}
	}
	return &ds, nil
}

// restoreJSONNumbers avoids rounding integer identifiers through float64 when
// materialized rows are read back from SQLite's JSON storage.
func restoreJSONNumbers(value any) any {
	switch v := value.(type) {
	case json.Number:
		if n, err := v.Int64(); err == nil {
			return n
		}
		if n, err := strconv.ParseUint(v.String(), 10, 64); err == nil {
			return n
		}
		if n, err := v.Float64(); err == nil {
			return n
		}
	case map[string]any:
		for key, item := range v {
			v[key] = restoreJSONNumbers(item)
		}
	case []any:
		for i, item := range v {
			v[i] = restoreJSONNumbers(item)
		}
	}
	return value
}

// ListDatasetsByProject returns all dataset metadata for a project, newest first.
func (s *Store) ListDatasetsByProject(projectID string) ([]*domain.Dataset, error) {
	rows, err := s.db.Query(
		`SELECT json_remove(data, '$.rows') FROM datasets WHERE project_id = ? ORDER BY created_at DESC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]*domain.Dataset, 0)
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var ds domain.Dataset
		if err := json.Unmarshal([]byte(data), &ds); err != nil {
			return nil, err
		}
		result = append(result, &ds)
	}
	return result, rows.Err()
}

// DeleteDataset removes dataset metadata by ID.
func (s *Store) DeleteDataset(id string) error {
	_, err := s.db.Exec(`DELETE FROM datasets WHERE id = ?`, id)
	return err
}

// ── Projects ──────────────────────────────────────────────────────────────────

func (s *Store) SaveProject(p *domain.Project) error {
	if p.ID == "" {
		p.ID = uuid.New().String()
	}
	now := time.Now()
	if p.CreatedAt.IsZero() {
		p.CreatedAt = now
	}
	p.UpdatedAt = now
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`
		INSERT INTO projects (id, name, directory, data, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name=excluded.name, data=excluded.data, updated_at=excluded.updated_at`,
		p.ID, p.Name, p.Directory, string(data),
		p.CreatedAt.Format(time.RFC3339), p.UpdatedAt.Format(time.RFC3339),
	)
	return err
}

func (s *Store) GetProject(id string) (*domain.Project, error) {
	return s.scanProject(s.db.QueryRow(`SELECT data FROM projects WHERE id = ?`, id))
}

func (s *Store) GetProjectByDirectory(dir string) (*domain.Project, error) {
	return s.scanProject(s.db.QueryRow(`SELECT data FROM projects WHERE directory = ?`, dir))
}

func (s *Store) ListProjects() ([]*domain.Project, error) {
	rows, err := s.db.Query(`SELECT data FROM projects ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]*domain.Project, 0)
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var p domain.Project
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			return nil, err
		}
		result = append(result, &p)
	}
	return result, rows.Err()
}

func (s *Store) scanProject(row *sql.Row) (*domain.Project, error) {
	var raw string
	if err := row.Scan(&raw); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("store: project not found")
		}
		return nil, err
	}
	var p domain.Project
	return &p, json.Unmarshal([]byte(raw), &p)
}

func (s *Store) DeleteProject(id string) error {
	// Cascade: delete all workflows (and their children) that belong to this project.
	wfs, err := s.ListWorkflowsByProject(id)
	if err != nil {
		return err
	}
	for _, wf := range wfs {
		if err := s.DeleteWorkflow(wf.ID); err != nil {
			return err
		}
	}
	_, err = s.db.Exec(`DELETE FROM projects WHERE id = ?`, id)
	return err
}

// ── Execution Events ──────────────────────────────────────────────────────────

// SaveExecutionEvent appends an event for a run.
func (s *Store) SaveExecutionEvent(runID, eventType, payload string) error {
	_, err := s.db.Exec(
		`INSERT INTO execution_events (id, run_id, type, payload, created_at) VALUES (?, ?, ?, ?, ?)`,
		uuid.New().String(), runID, eventType, payload, time.Now().Format(time.RFC3339))
	return err
}

// ListExecutionEvents returns all events for a run, oldest first.
func (s *Store) ListExecutionEvents(runID string) ([]map[string]string, error) {
	rows, err := s.db.Query(
		`SELECT id, run_id, type, payload, created_at FROM execution_events WHERE run_id = ? ORDER BY created_at`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []map[string]string
	for rows.Next() {
		var id, rid, typ, payload, createdAt string
		if err := rows.Scan(&id, &rid, &typ, &payload, &createdAt); err != nil {
			return nil, err
		}
		result = append(result, map[string]string{
			"id":        id,
			"runId":     rid,
			"type":      typ,
			"payload":   payload,
			"createdAt": createdAt,
		})
	}
	return result, rows.Err()
}
