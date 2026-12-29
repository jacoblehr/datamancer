// Package store persists workflow and run metadata to SQLite.
package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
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
	// created records that Open found no schema and made a new database.
	created bool
	// recipes serializes workflow writes: a recipe file and its record change
	// outside a single database transaction.
	recipes sync.Mutex
}

// Open opens (or creates) the SQLite database at dbPath.
func Open(dbPath string) (*Store, error) {
	// Snapshot paths are derived from the database's directory and stored
	// relative to it only when absolute, so a relative data directory would
	// otherwise be prefixed again on every read.
	dbPath, err := filepath.Abs(dbPath)
	if err != nil {
		return nil, fmt.Errorf("store: resolve database path: %w", err)
	}
	if err := restrictDatabase(dbPath); err != nil {
		return nil, fmt.Errorf("store: open %q: %w", dbPath, err)
	}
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

// Created reports whether Open made a new, empty database.
func (s *Store) Created() bool { return s.created }

// restrictDatabase keeps the metadata database, which holds data values,
// readable and writable by its owner only. A new file is created that way
// before SQLite opens it (the -wal and -shm files inherit its mode); group and
// other access is removed from existing ones.
func restrictDatabase(dbPath string) error {
	file, err := os.OpenFile(dbPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err == nil {
		return file.Close()
	}
	if !errors.Is(err, fs.ErrExist) {
		return err
	}
	// Only the mode is changed: opening and closing an existing database here
	// could drop SQLite's locks on it.
	for _, path := range []string{dbPath, dbPath + "-wal", dbPath + "-shm"} {
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o077 == 0 {
			continue
		}
		// A file owned by someone else cannot be changed; keep working with it.
		if err := os.Chmod(path, info.Mode().Perm()&0o600); err != nil {
			log.Printf("store: could not restrict %s: %v", path, err)
		}
	}
	return nil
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

// SchemaVersion identifies the metadata schema. Bump it whenever the schema
// or a stored record's shape changes. A database stamped with the previous
// version is upgraded in place by upgradeFromPrevious; any other version is
// refused rather than partially read.
const SchemaVersion = 7

// upgradeFromPrevious rewrites a SchemaVersion-1 database. Replace it (do not
// append) when bumping SchemaVersion.
var upgradeFromPrevious = []string{
	// Version 7 stores a run's published snapshot as outputDatasetId instead
	// of inside a one-element artifacts list.
	`UPDATE runs SET data = json_remove(
		CASE WHEN json_extract(data, '$.artifacts[0].meta.datasetId') IS NULL THEN data
		ELSE json_set(data, '$.outputDatasetId', json_extract(data, '$.artifacts[0].meta.datasetId')) END,
		'$.artifacts')`,
	// Run events are broadcast only; nothing read the persisted copy.
	`DROP TABLE execution_events`,
}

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
}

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

// SQLite appends rowid in ascending order to the index key, matching the
// tie-breaker in the workflow run list and its cursor.
const runHistoryIndex = `CREATE INDEX idx_runs_workflow_started ON runs(workflow_id, started_at DESC)`

// initSchema creates the schema in an empty database or verifies that an
// existing one was created with SchemaVersion.
func (s *Store) initSchema() error {
	var version, tables int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if err := s.db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'table'`).Scan(&tables); err != nil {
		return fmt.Errorf("inspect schema: %w", err)
	}
	statements, step := schema, "create schema"
	if tables > 0 {
		switch version {
		case SchemaVersion:
			return nil
		case SchemaVersion - 1:
			statements, step = upgradeFromPrevious, "upgrade schema"
		default:
			return fmt.Errorf("%w: %s has version %d, this build uses %d; move the data directory aside to start fresh",
				ErrUnsupportedSchema, s.dbPath, version, SchemaVersion)
		}
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	for _, stmt := range statements {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("%s: %w", step, err)
		}
	}
	if err := commitSchema(tx); err != nil {
		return err
	}
	s.created = tables == 0
	return nil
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
// definition is written to its recipe file first, and the file is put back if
// the record cannot be saved. A crash between the two leaves the new file,
// which is the definition that reads use.
func (s *Store) SaveWorkflow(wf *domain.Workflow) error {
	s.recipes.Lock()
	defer s.recipes.Unlock()
	if err := s.assignRecipePath(wf); err != nil {
		return err
	}
	staged, err := s.stageRecipeFile(s.db, wf)
	if err != nil {
		return err
	}
	defer staged.discard()
	previous, err := staged.previous()
	if err != nil {
		return err
	}
	if err := staged.publish(); err != nil {
		return err
	}
	if err := s.saveWorkflowRow(wf); err != nil {
		if restoreErr := staged.restore(previous); restoreErr != nil {
			return errors.Join(err, fmt.Errorf("restore recipe file: %w", restoreErr))
		}
		return err
	}
	return nil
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
	return wf, s.applyRecipeFile(s.db, wf)
}

// WorkflowProjectID looks up lifecycle ownership without opening the recipe file.
func (s *Store) WorkflowProjectID(ctx context.Context, id string) (string, error) {
	var projectID sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT project_id FROM workflows WHERE id = ?`, id).Scan(&projectID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("store: workflow %q %w", id, ErrNotFound)
	}
	return projectID.String, err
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
		if err := s.applyRecipeFile(s.db, wf); err != nil {
			wf.RecipeError = err.Error()
		}
	}
	return result, nil
}

// DeleteWorkflow removes a workflow with its runs and their execution events,
// and deletes its recipe file.
func (s *Store) DeleteWorkflow(id string) error {
	s.recipes.Lock()
	defer s.recipes.Unlock()
	var recipeRoot *os.Root
	var leaf string
	if wf, err := scanWorkflow(s.db.QueryRow(`SELECT data FROM workflows WHERE id = ?`, id), id); err == nil {
		recipeRoot, leaf, err = s.workflowRecipe(s.db, wf)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if recipeRoot != nil {
			defer recipeRoot.Close()
		}
	} else if !errors.Is(err, ErrNotFound) {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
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
	if recipeRoot != nil {
		if err := recipeRoot.Remove(leaf); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// ── Runs ──────────────────────────────────────────────────────────────────────

// SaveRun inserts or updates a run record. Inserting needs the owning workflow;
// a record already stored can always be updated, so it can be closed.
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
	result, err := s.db.Exec(`
		INSERT INTO runs (id, workflow_id, status, data, started_at, finished_at)
		SELECT ?, ?, ?, ?, ?, ?
		WHERE EXISTS (SELECT 1 FROM workflows WHERE id = ?)
			OR EXISTS (SELECT 1 FROM runs WHERE id = ? AND workflow_id = ?)
		ON CONFLICT(id) DO UPDATE SET
			status=excluded.status,
			data=excluded.data,
			finished_at=excluded.finished_at
		WHERE runs.workflow_id = excluded.workflow_id`,
		run.ID, run.WorkflowID, string(run.Status), string(data), sortable(run.StartedAt), finishedAt,
		run.WorkflowID, run.ID, run.WorkflowID,
	)
	return requireWorkflowWrite(result, err, "run", run.WorkflowID)
}

func requireWorkflowWrite(result sql.Result, err error, record, workflowID string) error {
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("store: cannot save %s: owning workflow %q %w", record, workflowID, ErrNotFound)
	}
	return nil
}

// GetRun returns a run by ID.
func (s *Store) GetRun(id string) (*domain.Run, error) {
	return s.GetRunContext(context.Background(), id)
}

// GetRunContext also bounds the wait for the metadata database connection.
func (s *Store) GetRunContext(ctx context.Context, id string) (*domain.Run, error) {
	row := s.db.QueryRowContext(ctx, `SELECT data FROM runs WHERE id = ?`, id)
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

// PreviousComparison finds the latest completed comparison for this step,
// including policy rejections but not partial execution or replays.
func (s *Store) PreviousComparison(ctx context.Context, run *domain.Run, stepID string) (string, error) {
	var id string
	err := s.db.QueryRowContext(ctx, `SELECT id FROM runs
		WHERE workflow_id = ? AND started_at <= ? AND id <> ?
		AND finished_at IS NOT NULL AND finished_at <= ?
		AND COALESCE(json_extract(data, '$.replayedFrom'), '') = ''
		AND EXISTS (SELECT 1 FROM json_each(data, '$.compareSummaries') c WHERE c.key = ?
			AND (status = 'succeeded' OR (status = 'failed' AND json_extract(c.value, '$.gateFailed') = 1
				AND json_extract(data, '$.checkFailure.stepId') = ?)))
		ORDER BY started_at DESC, rowid LIMIT 1`, run.WorkflowID, sortable(run.StartedAt), run.ID,
		sortable(run.StartedAt), stepID, stepID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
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

// SaveDataset stores dataset metadata. Row data lives only in the dataset's
// Parquet snapshot.
func (s *Store) SaveDataset(ds *domain.Dataset) error {
	now := time.Now()
	if ds.CreatedAt.IsZero() {
		ds.CreatedAt = now
	}
	meta := *ds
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

// ErrProjectNotEmpty refuses discarding a project that has anything in it.
var ErrProjectNotEmpty = errors.New("project has datasets or workflows")

// DiscardProject removes a project only while it has no datasets and no
// workflows, and therefore no runs, which exist only under a workflow. One
// statement checks and deletes, and the recipes lock keeps SaveWorkflow from
// landing in between.
func (s *Store) DiscardProject(id string) error {
	s.recipes.Lock()
	defer s.recipes.Unlock()
	result, err := s.db.Exec(`DELETE FROM projects WHERE id = ?
		AND NOT EXISTS (SELECT 1 FROM datasets WHERE project_id = projects.id)
		AND NOT EXISTS (SELECT 1 FROM workflows WHERE project_id = projects.id)`, id)
	if err != nil {
		return err
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if deleted == 0 {
		return ErrProjectNotEmpty
	}
	return nil
}

// DeleteProject forgets a project and its workflows' records. The project
// folder, with its recipe and data files, is left as it is.
func (s *Store) DeleteProject(id string) error {
	// Keep project membership stable against recipe creation while deleting
	// all metadata in one transaction. Leave the project files alone.
	s.recipes.Lock()
	defer s.recipes.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	for _, statement := range []string{
		`DELETE FROM runs WHERE workflow_id IN (SELECT id FROM workflows WHERE project_id = ?)`,
		`DELETE FROM automation_jobs WHERE workflow_id IN (SELECT id FROM workflows WHERE project_id = ?)`,
		`DELETE FROM automations WHERE workflow_id IN (SELECT id FROM workflows WHERE project_id = ?)`,
		`DELETE FROM workflows WHERE project_id = ?`,
		`DELETE FROM projects WHERE id = ?`,
	} {
		if _, err := tx.Exec(statement, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
