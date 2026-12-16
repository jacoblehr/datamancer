// Package store persists workflow and run metadata to SQLite.
package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"datamancer/src/backend/domain"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

// ErrNotFound is wrapped when a lookup requires an existing record, so
// callers can tell a missing record from a storage failure.
var ErrNotFound = errors.New("not found")

// ErrDatasetNotFound is the ErrNotFound of dataset lookups.
var ErrDatasetNotFound = fmt.Errorf("dataset %w", ErrNotFound)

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
	return filepath.Join(s.Dir(), "datasets", fmt.Sprintf("%x.parquet", sha256.Sum256([]byte(id))))
}

// timeLayout is fixed-width UTC with nanoseconds, so stored timestamps sort
// correctly as text (ORDER BY started_at etc.) even for events in the same second.
const timeLayout = "2006-01-02T15:04:05.000000000Z"

func sortable(t time.Time) string { return t.UTC().Format(timeLayout) }

// DB exposes the metadata database (for backups).
func (s *Store) DB() *sql.DB { return s.db }

// DBPath is the metadata database file.
func (s *Store) DBPath() string { return s.dbPath }

// Dir is the data directory holding the database and dataset snapshots.
func (s *Store) Dir() string { return filepath.Dir(s.dbPath) }

// Snapshot paths inside the data directory are stored relative to it, so the
// directory can be moved or restored elsewhere.
func (s *Store) relativePath(path string) string {
	if path == "" || !filepath.IsAbs(path) {
		return path
	}
	if rel, err := filepath.Rel(s.Dir(), path); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(rel)
	}
	return path
}

func (s *Store) absolutePath(path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(s.Dir(), filepath.FromSlash(path))
}

func (s *Store) decodeDataset(data string) (*domain.Dataset, error) {
	var ds domain.Dataset
	if err := json.Unmarshal([]byte(data), &ds); err != nil {
		return nil, err
	}
	ds.SnapshotPath = s.absolutePath(ds.SnapshotPath)
	return &ds, nil
}

// SchemaVersion identifies the metadata schema. Older versions are upgraded
// by the additive steps in migrations; databases from any other version
// (newer, or pre-versioning) are refused rather than partially read.
const SchemaVersion = 6

// ErrUnsupportedSchema means the data directory was written by a different
// Datamancer version.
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
	automationsTable,
	automationJobsTable,
	automationJobsActivityIndex,
	`CREATE INDEX idx_datasets_project ON datasets(project_id)`,
	`CREATE INDEX idx_workflows_project ON workflows(project_id)`,
	runHistoryIndex,
	`CREATE INDEX idx_events_run ON execution_events(run_id)`,
}

// workflowVersionsTable is created by migration 1 and dropped by migration 5,
// when in-app version history was removed (recipes are versioned in git).
const workflowVersionsTable = `CREATE TABLE workflow_versions (
		workflow_id TEXT NOT NULL,
		version     INTEGER NOT NULL,
		data        TEXT NOT NULL,
		saved_at    TEXT NOT NULL,
		PRIMARY KEY (workflow_id, version)
	)`

// automationsTable holds each workflow's watched-folder / schedule settings.
const automationsTable = `CREATE TABLE automations (
		workflow_id TEXT PRIMARY KEY,
		data        TEXT NOT NULL,
		updated_at  TEXT NOT NULL
	)`

const automationJobsTable = `CREATE TABLE automation_jobs (
		id TEXT PRIMARY KEY,
		workflow_id TEXT NOT NULL,
		state TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		data TEXT NOT NULL
	)`

const automationJobsActivityIndex = `CREATE INDEX idx_automation_jobs_activity
	ON automation_jobs(workflow_id, updated_at DESC, id)`

// reportTemplatesTable is created by migration 2 and dropped by migration 4,
// when saved snapshot-report templates were removed.
const reportTemplatesTable = `CREATE TABLE report_templates (
	id TEXT PRIMARY KEY, title TEXT NOT NULL, counts INTEGER NOT NULL,
	missing INTEGER NOT NULL, sample_rows INTEGER NOT NULL
)`

// SQLite appends rowid in ascending order to the index key, matching the
// tie-breaker in the workflow run list and its cursor.
const runHistoryIndex = `CREATE INDEX idx_runs_workflow_started ON runs(workflow_id, started_at DESC)`

// migrations[v] upgrades a database from version v to v+1. An upgraded
// database has the same schema as a fresh one.
var migrations = map[int][]string{
	1: {workflowVersionsTable, automationsTable,
		// The current state of each workflow becomes its first recorded version.
		`INSERT INTO workflow_versions (workflow_id, version, data, saved_at)
		 SELECT id, version, data, updated_at FROM workflows`},
	2: {automationJobsTable, automationJobsActivityIndex, reportTemplatesTable},
	3: {runHistoryIndex, `DROP INDEX idx_runs_workflow`},
	4: {`DROP TABLE IF EXISTS report_templates`},
	5: {`DROP TABLE IF EXISTS workflow_versions`},
}

// initSchema creates the schema in an empty database, upgrades an older one,
// or verifies that an existing one was created with SchemaVersion.
func (s *Store) initSchema() error {
	var version, tables int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if err := s.db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'table'`).Scan(&tables); err != nil {
		return fmt.Errorf("inspect schema: %w", err)
	}
	if tables > 0 {
		if version >= 1 && version < SchemaVersion {
			return s.migrate(version)
		}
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
	return commitSchema(tx)
}

// migrate upgrades the schema from version `from` to SchemaVersion in one
// transaction.
func (s *Store) migrate(from int) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	for v := from; v < SchemaVersion; v++ {
		for _, stmt := range migrations[v] {
			if _, err := tx.Exec(stmt); err != nil {
				return fmt.Errorf("upgrade schema from version %d: %w", v, err)
			}
		}
	}
	return commitSchema(tx)
}

func commitSchema(tx *sql.Tx) error {
	// PRAGMA takes no bind parameters; SchemaVersion is a constant integer.
	if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, SchemaVersion)); err != nil {
		return fmt.Errorf("stamp schema version: %w", err)
	}
	return tx.Commit()
}

// ── Workflows ─────────────────────────────────────────────────────────────────

// SaveWorkflow inserts or updates a workflow. A project workflow's
// definition is written to its recipe file first.
func (s *Store) SaveWorkflow(wf *domain.Workflow) error {
	if err := s.assignRecipePath(wf); err != nil {
		return err
	}
	if err := writeRecipeFile(wf); err != nil {
		return err
	}
	return s.saveWorkflowRow(wf)
}

// saveWorkflowRow writes the workflow's record without touching its file.
func (s *Store) saveWorkflowRow(wf *domain.Workflow) error {
	if wf.ID == "" {
		wf.ID = uuid.New().String()
	}
	now := time.Now()
	if wf.CreatedAt.IsZero() {
		wf.CreatedAt = now
	}
	wf.UpdatedAt = now
	wf.RecipeError = ""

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
		sortable(wf.CreatedAt), sortable(wf.UpdatedAt),
	)
	return err
}

// GetWorkflow returns a workflow by ID, read from its recipe file when it
// has one. An unreadable recipe file is an error: nothing runs a stale copy.
func (s *Store) GetWorkflow(id string) (*domain.Workflow, error) {
	wf, err := scanWorkflow(s.db.QueryRow(`SELECT data FROM workflows WHERE id = ?`, id), id)
	if err != nil {
		return nil, err
	}
	return wf, applyRecipeFile(wf)
}

// ListWorkflows returns all workflows ordered by updated_at descending.
func (s *Store) ListWorkflows() ([]*domain.Workflow, error) {
	return s.listWorkflows(`SELECT data FROM workflows ORDER BY updated_at DESC`)
}

// ListWorkflowsByProject returns all workflows for a given project, newest first.
func (s *Store) ListWorkflowsByProject(projectID string) ([]*domain.Workflow, error) {
	return s.listWorkflows(`SELECT data FROM workflows WHERE project_id = ? ORDER BY updated_at DESC`, projectID)
}

// listWorkflows reads the records, then their files. A file that cannot be
// read leaves the last saved copy, marked with RecipeError, so the workflow
// still appears and can be fixed.
func (s *Store) listWorkflows(query string, args ...any) ([]*domain.Workflow, error) {
	rows, err := s.db.Query(query, args...)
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
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, wf := range result {
		if err := applyRecipeFile(wf); err != nil {
			wf.RecipeError = err.Error()
		}
	}
	return result, nil
}

// DeleteWorkflow removes a workflow with its runs and their execution events,
// and deletes its recipe file.
func (s *Store) DeleteWorkflow(id string) error {
	return s.deleteWorkflow(id, true)
}

func (s *Store) deleteWorkflow(id string, removeFile bool) error {
	var path string
	if removeFile {
		if wf, err := scanWorkflow(s.db.QueryRow(`SELECT data FROM workflows WHERE id = ?`, id), id); err == nil {
			path = wf.RecipePath
		}
	}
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
	if _, err := tx.Exec(`DELETE FROM automation_jobs WHERE workflow_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM automations WHERE workflow_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM workflows WHERE id = ?`, id); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if path != "" {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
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
		finishedAt = sortable(*run.FinishedAt)
	}
	_, err = s.db.Exec(`
		INSERT INTO runs (id, workflow_id, status, data, started_at, finished_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			status=excluded.status,
			data=excluded.data,
			finished_at=excluded.finished_at`,
		run.ID, run.WorkflowID, string(run.Status), string(data),
		sortable(run.StartedAt), finishedAt,
	)
	return err
}

// GetRun returns a run by ID.
func (s *Store) GetRun(id string) (*domain.Run, error) {
	row := s.db.QueryRow(`SELECT data FROM runs WHERE id = ?`, id)
	var data string
	if err := row.Scan(&data); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("store: run %q %w", id, ErrNotFound)
		}
		return nil, err
	}
	var run domain.Run
	return &run, json.Unmarshal([]byte(data), &run)
}

// ListUnfinishedRuns returns runs still recorded as pending or running.
func (s *Store) ListUnfinishedRuns() ([]*domain.Run, error) {
	return s.queryRuns(context.Background(), `SELECT data FROM runs WHERE status IN (?, ?)`,
		string(domain.RunStatusPending), string(domain.RunStatusRunning))
}

// ListRuns returns all runs for a workflow, newest first.
func (s *Store) ListRuns(workflowID string) ([]*domain.Run, error) {
	return s.queryRuns(context.Background(), `SELECT data FROM runs WHERE workflow_id = ? ORDER BY started_at DESC, rowid`, workflowID)
}

// RunPage selects a bounded part of a workflow's newest-first history. Before
// anchors the page after a run ID and cannot be combined with a nonzero Offset.
// An empty Status includes all runs.
type RunPage struct {
	Limit, Offset int
	Before        string
	Status        domain.RunStatus
}

const runPageFilter = `SELECT data FROM runs WHERE workflow_id = ? AND (? = '' OR status = ?)`

// The upper bound lets SQLite seek directly to the cursor's timestamp,
// rather than scanning newer entries before applying the tie-breaker.
const runCursorQuery = runPageFilter + ` AND started_at <= ? AND (started_at < ? OR rowid > ?)
	ORDER BY started_at DESC, rowid LIMIT ?`

func (s *Store) ListRunPage(ctx context.Context, workflowID string, page RunPage) ([]*domain.Run, error) {
	if page.Limit < 1 || page.Offset < 0 || (page.Before != "" && page.Offset != 0) {
		return nil, errors.New("store: invalid run page")
	}
	status := string(page.Status)
	if page.Before == "" {
		return s.queryRuns(ctx, runPageFilter+` ORDER BY started_at DESC, rowid LIMIT ? OFFSET ?`, workflowID, status, status, page.Limit, page.Offset)
	}
	// Use the same ordering tuple as the list, including for tied timestamps.
	// The anchor belongs to this workflow but need not match the status filter.
	var startedAt string
	var rowID int64
	err := s.db.QueryRowContext(ctx, `SELECT started_at, rowid FROM runs WHERE workflow_id = ? AND id = ?`, workflowID, page.Before).Scan(&startedAt, &rowID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("store: run cursor %q %w", page.Before, ErrNotFound)
	}
	if err != nil {
		return nil, err
	}
	return s.queryRuns(ctx, runCursorQuery, workflowID, status, status, startedAt, startedAt, rowID, page.Limit)
}

// RunOverview returns the count and the latest run from the same read. An
// empty history has count zero and no latest run.
func (s *Store) RunOverview(ctx context.Context, workflowID string) (int, *domain.Run, error) {
	row := s.db.QueryRowContext(ctx, `SELECT data, (SELECT COUNT(*) FROM runs WHERE workflow_id = ?)
		FROM runs WHERE workflow_id = ? ORDER BY started_at DESC, rowid LIMIT 1`, workflowID, workflowID)
	var count int
	var data string
	if err := row.Scan(&data, &count); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, nil, nil
		}
		return 0, nil, fmt.Errorf("store: read run overview for workflow %q: %w", workflowID, err)
	}
	var latest domain.Run
	if err := json.Unmarshal([]byte(data), &latest); err != nil {
		return 0, nil, fmt.Errorf("store: decode latest run for workflow %q: %w", workflowID, err)
	}
	return count, &latest, nil
}

// RunBaseline returns the latest successful non-replay run in the same
// workflow with input statistics, started no later than run. It excludes run
// itself and returns nil, nil when there is no eligible baseline.
func (s *Store) RunBaseline(ctx context.Context, run *domain.Run) (*domain.Run, error) {
	row := s.db.QueryRowContext(ctx, `SELECT data FROM runs
		WHERE workflow_id = ? AND status = ? AND started_at <= ? AND id <> ?
			AND COALESCE(json_extract(data, '$.replayedFrom'), '') = ''
			AND json_type(data, '$.inputStats') = 'object'
		ORDER BY started_at DESC LIMIT 1`,
		run.WorkflowID, string(domain.RunStatusSucceeded), sortable(run.StartedAt), run.ID)
	var data string
	if err := row.Scan(&data); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("store: find drift baseline for workflow %q: %w", run.WorkflowID, err)
	}
	var baseline domain.Run
	if err := json.Unmarshal([]byte(data), &baseline); err != nil {
		return nil, fmt.Errorf("store: decode drift baseline for workflow %q: %w", run.WorkflowID, err)
	}
	return &baseline, nil
}

// queryRuns decodes the runs selected by query (one `data` column). The
// result is never nil, so an empty list encodes as [] in JSON.
func (s *Store) queryRuns(ctx context.Context, query string, args ...any) ([]*domain.Run, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	runs := make([]*domain.Run, 0)
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var run domain.Run
		if err := json.Unmarshal([]byte(data), &run); err != nil {
			return nil, err
		}
		runs = append(runs, &run)
	}
	return runs, rows.Err()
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
		id, p.DatasetID, string(data), sortable(time.Now()),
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
			return nil, fmt.Errorf("store: profile for dataset %q %w", datasetID, ErrNotFound)
		}
		return nil, err
	}
	var p domain.Profile
	return &p, json.Unmarshal([]byte(data), &p)
}

// ── Datasets ──────────────────────────────────────────────────────────────────

// SaveDataset persists metadata and materialized rows. Disk-backed CSV imports
// store a private snapshot path instead of embedding their rows in SQLite.
// SaveDataset stores dataset metadata. Row data lives only in the dataset's
// Parquet snapshot; any Rows on ds are not stored.
func (s *Store) SaveDataset(ds *domain.Dataset) error {
	now := time.Now()
	if ds.CreatedAt.IsZero() {
		ds.CreatedAt = now
	}
	meta := *ds
	meta.Rows = nil
	meta.SnapshotPath = s.relativePath(ds.SnapshotPath)
	data, err := json.Marshal(&meta)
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
		sortable(ds.CreatedAt), sortable(now),
	)
	return err
}

// GetDataset returns dataset metadata.
func (s *Store) GetDataset(id string) (*domain.Dataset, error) {
	var data string
	if err := s.db.QueryRow(`SELECT data FROM datasets WHERE id = ?`, id).Scan(&data); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("%w: %q", ErrDatasetNotFound, id)
		}
		return nil, err
	}
	return s.decodeDataset(data)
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
		ds, err := s.decodeDataset(data)
		if err != nil {
			return nil, err
		}
		result = append(result, ds)
	}
	return result, rows.Err()
}

// ListAllDatasets returns metadata of every dataset.
func (s *Store) ListAllDatasets() ([]*domain.Dataset, error) {
	rows, err := s.db.Query(`SELECT data FROM datasets ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []*domain.Dataset
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		ds, err := s.decodeDataset(data)
		if err != nil {
			return nil, err
		}
		result = append(result, ds)
	}
	return result, rows.Err()
}

// ListAllRuns returns every run, newest first.
func (s *Store) ListAllRuns() ([]*domain.Run, error) {
	return s.queryRuns(context.Background(), `SELECT data FROM runs ORDER BY started_at DESC`)
}

// DeleteDataset removes dataset metadata by ID.
// FindDatasetByMeta returns the ID of the newest dataset whose Meta[key]
// equals value, or ErrDatasetNotFound.
func (s *Store) FindDatasetByMeta(key, value string) (string, error) {
	var id string
	err := s.db.QueryRow(`SELECT id FROM datasets WHERE json_extract(data, '$.meta.' || ?) = ? ORDER BY created_at DESC LIMIT 1`, key, value).Scan(&id)
	if err == sql.ErrNoRows {
		return "", fmt.Errorf("%w: meta %s=%s", ErrDatasetNotFound, key, value)
	}
	return id, err
}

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
		p.ID, p.Name, projectDirectoryKey(p), string(data),
		sortable(p.CreatedAt), sortable(p.UpdatedAt),
	)
	return err
}

// projectDirectoryKey is the value stored in the unique directory column.
// Projects without a directory (all app-created projects) get a per-project
// placeholder so any number of them can coexist.
func projectDirectoryKey(p *domain.Project) string {
	if p.Directory == "" {
		return "project:" + p.ID
	}
	return p.Directory
}

func (s *Store) GetProject(id string) (*domain.Project, error) {
	return s.scanProject(s.db.QueryRow(`SELECT data FROM projects WHERE id = ?`, id))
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
			return nil, fmt.Errorf("store: project %w", ErrNotFound)
		}
		return nil, err
	}
	var p domain.Project
	return &p, json.Unmarshal([]byte(raw), &p)
}

// DeleteProject forgets a project and its workflows' records. The project
// folder, with its recipe and data files, is left as it is.
func (s *Store) DeleteProject(id string) error {
	wfs, err := s.ListWorkflowsByProject(id)
	if err != nil {
		return err
	}
	for _, wf := range wfs {
		if err := s.deleteWorkflow(wf.ID, false); err != nil {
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
		uuid.New().String(), runID, eventType, payload, sortable(time.Now()))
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
