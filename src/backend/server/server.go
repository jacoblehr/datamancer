// Package server runs the HTTP IPC server that the Tauri shell calls.
// It binds to an OS-assigned port and prints "PORT=<n>" to stdout so the
// Tauri sidecar driver can discover it.
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"refinery/src/backend/domain"
	"refinery/src/backend/duckdb"
	"refinery/src/backend/events"
	"refinery/src/backend/scheduler"
	"refinery/src/backend/store"

	"github.com/google/uuid"
)

// maxDatasetCacheSize bounds the dataset metadata cache and its DuckDB views.
const maxDatasetCacheSize = 20

// revertSnapshotTTL is the window during which an undo revert is available.
const revertSnapshotTTL = 5 * time.Minute

type snapshotEntry struct {
	dataset   *domain.Dataset // metadata of the pre-commit input
	expiresAt time.Time
}

// Server holds the HTTP mux and shared application dependencies.
type Server struct {
	store     *store.Store
	hub       *events.Hub
	sched     *scheduler.Scheduler
	mux       *http.ServeMux
	datasetMu sync.RWMutex
	// datasets caches dataset metadata (never rows), keyed by dataset ID.
	datasets    map[string]*domain.Dataset
	datasetKeys []string // insertion order for FIFO eviction
	// snapshotWork allows concurrent imports, commits and runs, but excludes
	// cleanup, backup and explicit deletion until their file and metadata
	// changes are complete. It coordinates one backend per data directory.
	snapshotWork sync.RWMutex
	// snapshots holds pre-commit dataset snapshots keyed by "datasetId:stepId".
	snapshotMu sync.Mutex
	snapshots  map[string]snapshotEntry
	// duckDB runs disk-backed CSV/Parquet work with a shared memory/spill budget.
	duckDB *duckdb.Store
	// csvTables maps dataset ID → DuckDB table name for lazily-paged datasets.
	csvTables       map[string]string
	csvTableMu      sync.RWMutex
	automationLocks automationLocks
}

// New creates a Server wired to the given store, event hub, and scheduler.
func New(st *store.Store, hub *events.Hub, sched *scheduler.Scheduler) *Server {
	// Spill directories live under the data directory and are swept at
	// startup (one backend per data directory, as with its SQLite database).
	tempRoot := ""
	if st != nil {
		tempRoot = filepath.Join(st.Dir(), "tmp")
		if err := duckdb.SweepTempRoot(tempRoot); err != nil {
			log.Printf("server: clean temporary directory: %v", err)
		}
	}
	dk, dkErr := duckdb.OpenIn("", tempRoot)
	if dkErr != nil {
		log.Printf("server: open duckdb (large-file support disabled): %v", dkErr)
	} else {
		log.Printf("server: engine budget: %s", dk.Budget())
	}

	s := &Server{
		store:     st,
		hub:       hub,
		sched:     sched,
		mux:       http.NewServeMux(),
		datasets:  make(map[string]*domain.Dataset),
		snapshots: make(map[string]snapshotEntry),
		duckDB:    dk,
		csvTables: make(map[string]string),
	}
	s.recoverOrphanedRuns()
	s.registerSchedulerEvents()
	s.registerRoutes()
	return s
}

// interruptedRunMessage marks runs a previous backend left unfinished.
const interruptedRunMessage = "interrupted: Refinery stopped before this run finished; no output was recorded for it"

// recoverOrphanedRuns fails runs still recorded as pending or running. Each
// data directory has a single writer, so at startup no job can own them.
func (s *Server) recoverOrphanedRuns() {
	if s.store == nil {
		return
	}
	runs, err := s.store.ListUnfinishedRuns()
	if err != nil {
		log.Printf("server: list unfinished runs: %v", err)
		return
	}
	for _, run := range runs {
		if err := s.failRun(run, interruptedRunMessage); err != nil {
			log.Printf("server: mark run %s interrupted: %v", run.ID, err)
		}
	}
}

func (s *Server) registerSchedulerEvents() {
	if s.sched == nil {
		return
	}
	s.sched.OnStateChange(func(job *scheduler.Job) {
		s.handleSchedulerStateChange(job)
	})
}

func (s *Server) handleSchedulerStateChange(job *scheduler.Job) {
	if job == nil || job.RunID == "" {
		return
	}
	payload := map[string]interface{}{
		"runId":      job.RunID,
		"workflowId": job.WorkflowID,
		"nodeId":     job.NodeID,
		"state":      string(job.State),
	}
	switch job.State {
	case scheduler.JobStateRunning:
		s.publishRunEvent(job.RunID, "run.started", payload)
	case scheduler.JobStateDone:
		s.publishRunEvent(job.RunID, "run.completed", payload)
	case scheduler.JobStateFailed:
		msg := "run failed"
		if job.Err != nil {
			msg = job.Err.Error()
			payload["error"] = msg
		}
		s.publishRunEvent(job.RunID, "run.failed", payload)
		s.publishRunEvent(job.RunID, "run.progress", events.RunProgressPayload{
			RunID:   job.RunID,
			NodeID:  job.NodeID,
			Phase:   string(job.State),
			Message: msg,
		})
	case scheduler.JobStateCancelled:
		s.publishRunEvent(job.RunID, "run.progress", events.RunProgressPayload{
			RunID:   job.RunID,
			NodeID:  job.NodeID,
			Phase:   string(job.State),
			Message: "run cancelled",
		})
	}
}

func (s *Server) publishRunEvent(runID, eventType string, payload interface{}) {
	if s.hub != nil {
		s.hub.Publish(eventType, payload)
	}
	if s.store == nil {
		return
	}
	data, err := json.Marshal(payload)
	if err != nil {
		log.Printf("server: marshal event %q: %v", eventType, err)
		return
	}
	if err := s.store.SaveExecutionEvent(runID, eventType, string(data)); err != nil {
		log.Printf("server: persist event %q for run %q: %v", eventType, runID, err)
	}
}

// cacheDataset caches a dataset's metadata (rows are never cached), evicting
// the oldest entries and their DuckDB views beyond maxDatasetCacheSize.
func (s *Server) cacheDataset(ds *domain.Dataset) {
	meta := datasetSummary(ds)
	var evicted []string
	s.datasetMu.Lock()
	if _, exists := s.datasets[ds.ID]; !exists {
		s.datasetKeys = append(s.datasetKeys, ds.ID)
	}
	s.datasets[ds.ID] = &meta
	for len(s.datasetKeys) > maxDatasetCacheSize {
		id := s.datasetKeys[0]
		s.datasetKeys = s.datasetKeys[1:]
		delete(s.datasets, id)
		evicted = append(evicted, id)
	}
	s.datasetMu.Unlock()
	for _, id := range evicted {
		s.dropCSVTable(id)
	}
}

// dropCSVTable removes the DuckDB view associated with a dataset, if any.
func (s *Server) dropCSVTable(id string) {
	s.csvTableMu.Lock()
	defer s.csvTableMu.Unlock()
	if viewName, ok := s.csvTables[id]; ok {
		if s.duckDB != nil {
			_ = s.duckDB.DropView(context.Background(), viewName)
		}
		delete(s.csvTables, id)
	}
}

func (s *Server) removeDataset(id string) {
	s.datasetMu.Lock()
	delete(s.datasets, id)
	for i, k := range s.datasetKeys {
		if k == id {
			s.datasetKeys = append(s.datasetKeys[:i], s.datasetKeys[i+1:]...)
			break
		}
	}
	s.datasetMu.Unlock()
	s.dropCSVTable(id)
}

// storeSnapshot records a commit's input metadata for undo. The input's
// Parquet snapshot is immutable, so metadata is all a revert needs.
func (s *Server) storeSnapshot(datasetID, stepID string, ds *domain.Dataset) {
	meta := datasetSummary(ds)
	s.snapshotMu.Lock()
	defer s.snapshotMu.Unlock()
	if s.snapshots == nil {
		s.snapshots = make(map[string]snapshotEntry)
	}
	now := time.Now()
	for key, entry := range s.snapshots {
		if now.After(entry.expiresAt) {
			delete(s.snapshots, key)
		}
	}
	s.snapshots[datasetID+":"+stepID] = snapshotEntry{dataset: &meta, expiresAt: now.Add(revertSnapshotTTL)}
	for len(s.snapshots) > maxDatasetCacheSize {
		oldest := ""
		var expiry time.Time
		for key, entry := range s.snapshots {
			if oldest == "" || entry.expiresAt.Before(expiry) {
				oldest, expiry = key, entry.expiresAt
			}
		}
		delete(s.snapshots, oldest)
	}
}

// getSnapshot retrieves a valid undo entry for a (datasetId, stepId) pair.
func (s *Server) getSnapshot(datasetID, stepID string) (*domain.Dataset, bool) {
	s.snapshotMu.Lock()
	defer s.snapshotMu.Unlock()
	key := datasetID + ":" + stepID
	entry, ok := s.snapshots[key]
	if !ok {
		return nil, false
	}
	if time.Now().After(entry.expiresAt) {
		delete(s.snapshots, key)
		return nil, false
	}
	meta := datasetSummary(entry.dataset)
	return &meta, true
}

// restoreDataset reopens a dataset's immutable Parquet snapshot. A missing or
// corrupt snapshot is an error, never an empty table.
func (s *Server) restoreDataset(ctx context.Context, id string) error {
	if s.store == nil {
		return fmt.Errorf("%w: %q", store.ErrDatasetNotFound, id)
	}
	meta, err := s.store.GetDataset(id)
	if err != nil {
		return err
	}
	if meta.SnapshotPath == "" || s.duckDB == nil {
		return fmt.Errorf("dataset %q has no snapshot", id)
	}
	view := "import_" + strings.ReplaceAll(uuid.New().String(), "-", "_")
	if err := s.duckDB.OpenParquetView(ctx, meta.SnapshotPath, view); err != nil {
		return err
	}
	s.cacheDataset(meta)
	s.csvTableMu.Lock()
	s.csvTables[id] = view
	s.csvTableMu.Unlock()
	return nil
}

// Start binds to a random loopback port, prints the launch token and port to
// stdout for the Tauri shell, and serves authenticated requests only.
//
// There is deliberately no CORS support: the webview reaches HTTP only through
// the Rust proxy (no Origin), so no browser origin needs cross-origin access.
func (s *Server) Start() error { return s.Serve(context.Background()) }

// Serve is Start, shutting down gracefully when ctx is cancelled: in-flight
// requests get operationTimeout to finish.
func (s *Server) Serve(ctx context.Context) error {
	token, err := newAuthToken()
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("server: listen: %w", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	// TOKEN must precede PORT: the Tauri driver treats PORT as "ready".
	fmt.Fprintf(os.Stdout, "TOKEN=%s\nPORT=%d\n", token, port)

	// Authenticate before admission so unauthenticated requests cannot
	// occupy operation budget slots.
	srv := &http.Server{Handler: withLocalAuth(token, port, withOperationBudget(s.mux)), ReadHeaderTimeout: 30 * time.Second}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), operationTimeout)
		defer cancel()
		return srv.Shutdown(shutdown)
	}
}

// Close releases the DuckDB engine (removing its spill directory).
func (s *Server) Close() error {
	if s.duckDB != nil {
		return s.duckDB.Close()
	}
	return nil
}

// writeJSON marshals v to JSON, then writes the response.
// Marshalling first ensures encoding errors don't produce a partial response
// body with an already-committed 200 status line.
func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	b, err := json.Marshal(v)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error":"response encoding error"}`)) //nolint:errcheck
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(b) //nolint:errcheck
}

// writeError writes a JSON error response.
func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// internalError logs err and returns a generic 500 to the client.
// Never use err.Error() directly in HTTP responses — it may leak internals.
func (s *Server) internalError(w http.ResponseWriter, err error) {
	log.Printf("ERROR: %v", err)
	writeError(w, http.StatusInternalServerError, "internal server error")
}

const maxRequestBodyBytes = 4 << 20 // 4 MiB

// readBody decodes a JSON request body into v.
func readBody(w http.ResponseWriter, r *http.Request, v interface{}) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(v)
}
