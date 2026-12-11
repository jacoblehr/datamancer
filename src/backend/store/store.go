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
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("store: migrate: %w", err)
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

// migrate creates tables if they don't exist.
func (s *Store) migrate() error {
	stmts := []string{
		// Projects
		`CREATE TABLE IF NOT EXISTS projects (
			id         TEXT PRIMARY KEY,
			name       TEXT NOT NULL,
			directory  TEXT NOT NULL UNIQUE,
			data       TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		// Workflows
		`CREATE TABLE IF NOT EXISTS workflows (
			id         TEXT PRIMARY KEY,
			project_id TEXT,
			name       TEXT NOT NULL,
			version    INTEGER NOT NULL DEFAULT 1,
			data       TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		// Workflow versions (recipe snapshots)
		`CREATE TABLE IF NOT EXISTS workflow_versions (
			id          TEXT PRIMARY KEY,
			workflow_id TEXT NOT NULL,
			version     INTEGER NOT NULL,
			recipe_yaml TEXT NOT NULL,
			created_at  TEXT NOT NULL
		)`,
		// DAG nodes
		`CREATE TABLE IF NOT EXISTS nodes (
			id          TEXT PRIMARY KEY,
			workflow_id TEXT NOT NULL,
			type        TEXT NOT NULL,
			name        TEXT NOT NULL,
			runtime     TEXT NOT NULL,
			spec_json   TEXT,
			state       TEXT NOT NULL DEFAULT 'idle',
			cache_key   TEXT,
			created_at  TEXT NOT NULL,
			updated_at  TEXT NOT NULL
		)`,
		// DAG edges
		`CREATE TABLE IF NOT EXISTS edges (
			from_node_id TEXT NOT NULL,
			to_node_id   TEXT NOT NULL,
			kind         TEXT NOT NULL DEFAULT 'data',
			PRIMARY KEY (from_node_id, to_node_id)
		)`,
		// Artifacts
		`CREATE TABLE IF NOT EXISTS artifacts (
			id               TEXT PRIMARY KEY,
			kind             TEXT NOT NULL,
			storage_uri      TEXT NOT NULL,
			schema_json      TEXT,
			content_hash     TEXT,
			created_by_node  TEXT,
			run_id           TEXT,
			workflow_id      TEXT,
			name             TEXT,
			data             TEXT,
			created_at       TEXT NOT NULL
		)`,
		// Execution runs (expanded from old runs table)
		`CREATE TABLE IF NOT EXISTS runs (
			id          TEXT PRIMARY KEY,
			workflow_id TEXT NOT NULL,
			node_id     TEXT,
			status      TEXT NOT NULL,
			cache_hit   INTEGER NOT NULL DEFAULT 0,
			data        TEXT NOT NULL,
			started_at  TEXT NOT NULL,
			finished_at TEXT,
			log_uri     TEXT
		)`,
		// Execution events (log entries per run)
		`CREATE TABLE IF NOT EXISTS execution_events (
			id         TEXT PRIMARY KEY,
			run_id     TEXT NOT NULL,
			type       TEXT NOT NULL,
			payload    TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		// Input contracts
		`CREATE TABLE IF NOT EXISTS input_contracts (
			id          TEXT PRIMARY KEY,
			workflow_id TEXT NOT NULL,
			name        TEXT NOT NULL,
			data        TEXT NOT NULL,
			created_at  TEXT NOT NULL
		)`,
		// Binding profiles (history of matched inputs)
		`CREATE TABLE IF NOT EXISTS binding_profiles (
			id          TEXT PRIMARY KEY,
			workflow_id TEXT NOT NULL,
			contract_id TEXT NOT NULL,
			data        TEXT NOT NULL,
			created_at  TEXT NOT NULL
		)`,
		// Column mappings
		`CREATE TABLE IF NOT EXISTS column_mappings (
			id               TEXT PRIMARY KEY,
			binding_id       TEXT NOT NULL,
			logical_name     TEXT NOT NULL,
			physical_name    TEXT NOT NULL,
			confidence       REAL NOT NULL DEFAULT 0,
			created_at       TEXT NOT NULL
		)`,
		// Dataset profiles
		`CREATE TABLE IF NOT EXISTS profiles (
			id         TEXT PRIMARY KEY,
			dataset_id TEXT NOT NULL,
			data       TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		// Indexes
		// Dataset metadata (persists imported datasets across restarts)
		`CREATE TABLE IF NOT EXISTS datasets (
			id         TEXT PRIMARY KEY,
			project_id TEXT,
			name       TEXT NOT NULL,
			data       TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_datasets_project ON datasets(project_id)`,
		`CREATE INDEX IF NOT EXISTS idx_workflows_project ON workflows(project_id)`,
		`CREATE INDEX IF NOT EXISTS idx_runs_workflow ON runs(workflow_id)`,
		`CREATE INDEX IF NOT EXISTS idx_runs_node ON runs(node_id)`,
		`CREATE INDEX IF NOT EXISTS idx_nodes_workflow ON nodes(workflow_id)`,
		`CREATE INDEX IF NOT EXISTS idx_events_run ON execution_events(run_id)`,
		`CREATE INDEX IF NOT EXISTS idx_artifacts_workflow ON artifacts(workflow_id)`,
		`CREATE INDEX IF NOT EXISTS idx_artifacts_run ON artifacts(run_id)`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("migrate stmt %q: %w", stmt[:min(40, len(stmt))], err)
		}
	}
	return nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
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

// DeleteWorkflow removes a workflow and all of its associated data:
// execution_events, runs, edges (on nodes belonging to this workflow), and nodes.
func (s *Store) DeleteWorkflow(id string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	// Execution events for every run in this workflow.
	if _, err := tx.Exec(
		`DELETE FROM execution_events WHERE run_id IN (SELECT id FROM runs WHERE workflow_id = ?)`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM runs WHERE workflow_id = ?`, id); err != nil {
		return err
	}
	// Edges that connect nodes belonging to this workflow.
	if _, err := tx.Exec(
		`DELETE FROM edges WHERE from_node_id IN (SELECT id FROM nodes WHERE workflow_id = ?)
		    OR to_node_id IN (SELECT id FROM nodes WHERE workflow_id = ?)`, id, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM nodes WHERE workflow_id = ?`, id); err != nil {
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

// ── Artifacts ─────────────────────────────────────────────────────────────────

func (s *Store) SaveArtifact(a *domain.Artifact) error {
	if a.ID == "" {
		a.ID = uuid.New().String()
	}
	if a.CreatedAt.IsZero() {
		a.CreatedAt = time.Now()
	}
	data, err := json.Marshal(a)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`
		INSERT INTO artifacts
			(id, kind, storage_uri, schema_json, content_hash, created_by_node, run_id, workflow_id, name, data, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			data=excluded.data, content_hash=excluded.content_hash`,
		a.ID, string(a.Type), a.Path, nil, nil, a.StepID, a.RunID, nil, a.Name,
		string(data), a.CreatedAt.Format(time.RFC3339),
	)
	return err
}

func (s *Store) GetArtifact(id string) (*domain.Artifact, error) {
	row := s.db.QueryRow(`SELECT data FROM artifacts WHERE id = ?`, id)
	var raw string
	if err := row.Scan(&raw); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("store: artifact %q not found", id)
		}
		return nil, err
	}
	var a domain.Artifact
	return &a, json.Unmarshal([]byte(raw), &a)
}

func (s *Store) ListArtifactsByRun(runID string) ([]*domain.Artifact, error) {
	return s.listArtifacts(`SELECT data FROM artifacts WHERE run_id = ? ORDER BY created_at DESC`, runID)
}

func (s *Store) ListArtifactsByWorkflow(workflowID string) ([]*domain.Artifact, error) {
	return s.listArtifacts(`SELECT data FROM artifacts WHERE workflow_id = ? ORDER BY created_at DESC`, workflowID)
}

func (s *Store) listArtifacts(query string, args ...any) ([]*domain.Artifact, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]*domain.Artifact, 0)
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var a domain.Artifact
		if err := json.Unmarshal([]byte(raw), &a); err != nil {
			return nil, err
		}
		result = append(result, &a)
	}
	return result, rows.Err()
}

// ── Execution Events ──────────────────────────────────────────────────────────

// SaveEvent appends an execution event (log entry) for a run.
func (s *Store) SaveEvent(runID, eventType string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		`INSERT INTO execution_events (id, run_id, type, payload, created_at) VALUES (?, ?, ?, ?, ?)`,
		uuid.New().String(), runID, eventType, string(data), time.Now().Format(time.RFC3339),
	)
	return err
}

// ListEvents returns all events for a run, oldest first.
func (s *Store) ListEvents(runID string) ([]map[string]any, error) {
	rows, err := s.db.Query(
		`SELECT type, payload, created_at FROM execution_events WHERE run_id = ? ORDER BY created_at ASC`,
		runID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]map[string]any, 0)
	for rows.Next() {
		var evType, payload, createdAt string
		if err := rows.Scan(&evType, &payload, &createdAt); err != nil {
			return nil, err
		}
		var p any
		_ = json.Unmarshal([]byte(payload), &p)
		result = append(result, map[string]any{
			"type":      evType,
			"payload":   p,
			"createdAt": createdAt,
		})
	}
	return result, rows.Err()
}

// ── Binding Profiles ──────────────────────────────────────────────────────────

// SaveBindingProfile stores a completed binding for future drift comparison.
func (s *Store) SaveBindingProfile(workflowID, contractID string, profile any) error {
	data, err := json.Marshal(profile)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		`INSERT INTO binding_profiles (id, workflow_id, contract_id, data, created_at) VALUES (?, ?, ?, ?, ?)`,
		uuid.New().String(), workflowID, contractID, string(data), time.Now().Format(time.RFC3339),
	)
	return err
}

// GetLatestBindingProfile returns the most recent binding profile for a workflow+contract.
func (s *Store) GetLatestBindingProfile(workflowID, contractID string) (map[string]any, error) {
	row := s.db.QueryRow(
		`SELECT data FROM binding_profiles WHERE workflow_id = ? AND contract_id = ? ORDER BY created_at DESC LIMIT 1`,
		workflowID, contractID,
	)
	var raw string
	if err := row.Scan(&raw); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil // no history yet
		}
		return nil, err
	}
	var m map[string]any
	return m, json.Unmarshal([]byte(raw), &m)
}

// ── Workflow Versions ─────────────────────────────────────────────────────────

// SaveWorkflowVersion saves a YAML recipe snapshot for a workflow version.
func (s *Store) SaveWorkflowVersion(workflowID string, version int, recipeYAML string) error {
	_, err := s.db.Exec(
		`INSERT OR IGNORE INTO workflow_versions (id, workflow_id, version, recipe_yaml, created_at) VALUES (?, ?, ?, ?, ?)`,
		uuid.New().String(), workflowID, version, recipeYAML, time.Now().Format(time.RFC3339),
	)
	return err
}

// GetWorkflowVersion retrieves a specific YAML recipe snapshot.
func (s *Store) GetWorkflowVersion(workflowID string, version int) (string, error) {
	row := s.db.QueryRow(
		`SELECT recipe_yaml FROM workflow_versions WHERE workflow_id = ? AND version = ?`,
		workflowID, version,
	)
	var yaml string
	if err := row.Scan(&yaml); err != nil {
		if err == sql.ErrNoRows {
			return "", fmt.Errorf("store: version %d of workflow %q not found", version, workflowID)
		}
		return "", err
	}
	return yaml, nil
}

// ── Nodes ─────────────────────────────────────────────────────────────────────

// SaveNode inserts or updates a compute node.
func (s *Store) SaveNode(n *domain.Node) error {
	if n.ID == "" {
		n.ID = uuid.New().String()
	}
	now := time.Now()
	if n.CreatedAt.IsZero() {
		n.CreatedAt = now
	}
	n.UpdatedAt = now
	specJSON := "{}"
	if len(n.SpecJSON) > 0 {
		specJSON = string(n.SpecJSON)
	}
	_, err := s.db.Exec(`
		INSERT INTO nodes (id, workflow_id, type, name, runtime, spec_json, state, cache_key, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name=excluded.name, runtime=excluded.runtime,
			spec_json=excluded.spec_json, state=excluded.state,
			cache_key=excluded.cache_key, updated_at=excluded.updated_at`,
		n.ID, n.WorkflowID, string(n.Type), n.Name, string(n.Runtime),
		specJSON, string(n.State), n.CacheKey,
		n.CreatedAt.Format(time.RFC3339), n.UpdatedAt.Format(time.RFC3339),
	)
	return err
}

// GetNode retrieves a node by ID.
func (s *Store) GetNode(id string) (*domain.Node, error) {
	row := s.db.QueryRow(
		`SELECT id, workflow_id, type, name, runtime, spec_json, state, cache_key, created_at, updated_at FROM nodes WHERE id = ?`, id)
	return scanNode(row)
}

// ListNodesByWorkflow returns all nodes for a workflow, ordered by creation time.
func (s *Store) ListNodesByWorkflow(workflowID string) ([]*domain.Node, error) {
	rows, err := s.db.Query(
		`SELECT id, workflow_id, type, name, runtime, spec_json, state, cache_key, created_at, updated_at
		 FROM nodes WHERE workflow_id = ? ORDER BY created_at`, workflowID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []*domain.Node
	for rows.Next() {
		n, err := scanNode(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, n)
	}
	if result == nil {
		result = []*domain.Node{}
	}
	return result, rows.Err()
}

// UpdateNodeState sets a single node's state field.
func (s *Store) UpdateNodeState(id string, state domain.NodeState) error {
	_, err := s.db.Exec(`UPDATE nodes SET state = ?, updated_at = ? WHERE id = ?`,
		string(state), time.Now().Format(time.RFC3339), id)
	return err
}

// DeleteNode removes a node and its incident edges.
func (s *Store) DeleteNode(id string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if _, err := tx.Exec(`DELETE FROM edges WHERE from_node_id = ? OR to_node_id = ?`, id, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM nodes WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

type nodeScanner interface {
	Scan(dest ...any) error
}

func scanNode(row nodeScanner) (*domain.Node, error) {
	var n domain.Node
	var specJSON, createdAt, updatedAt string
	if err := row.Scan(&n.ID, &n.WorkflowID, &n.Type, &n.Name, &n.Runtime,
		&specJSON, &n.State, &n.CacheKey, &createdAt, &updatedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	n.SpecJSON = json.RawMessage(specJSON)
	n.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	n.UpdatedAt, _ = time.Parse(time.RFC3339, updatedAt)
	return &n, nil
}

// ── Edges ─────────────────────────────────────────────────────────────────────

// SaveEdge inserts a directed edge (idempotent via OR IGNORE).
func (s *Store) SaveEdge(fromNodeID, toNodeID string, kind domain.EdgeKind) error {
	_, err := s.db.Exec(
		`INSERT OR IGNORE INTO edges (from_node_id, to_node_id, kind) VALUES (?, ?, ?)`,
		fromNodeID, toNodeID, string(kind))
	return err
}

// DeleteEdge removes a directed edge.
func (s *Store) DeleteEdge(fromNodeID, toNodeID string) error {
	_, err := s.db.Exec(`DELETE FROM edges WHERE from_node_id = ? AND to_node_id = ?`, fromNodeID, toNodeID)
	return err
}

// ListEdgesByWorkflow returns all edges connecting nodes in the given workflow.
func (s *Store) ListEdgesByWorkflow(workflowID string) ([]domain.Edge, error) {
	rows, err := s.db.Query(`
		SELECT e.from_node_id, e.to_node_id, e.kind
		FROM edges e
		JOIN nodes n ON n.id = e.from_node_id
		WHERE n.workflow_id = ?`, workflowID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []domain.Edge
	for rows.Next() {
		var e domain.Edge
		if err := rows.Scan(&e.FromNodeID, &e.ToNodeID, &e.Kind); err != nil {
			return nil, err
		}
		result = append(result, e)
	}
	return result, rows.Err()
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
