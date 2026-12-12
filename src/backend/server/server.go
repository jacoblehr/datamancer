// Package server runs the HTTP IPC server that the Tauri shell calls.
// It binds to an OS-assigned port and prints "PORT=<n>" to stdout so the
// Tauri sidecar driver can discover it.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"refinery/src/backend/assist"
	"refinery/src/backend/domain"
	"refinery/src/backend/duckdb"
	"refinery/src/backend/events"
	"refinery/src/backend/scheduler"
	"refinery/src/backend/store"

	"github.com/google/uuid"
)

// maxDatasetCacheSize bounds the dataset metadata cache.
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
	duckDB          *duckdb.Store
	automationLocks automationLocks
	assist          assistState
}

// New creates a Server wired to the given store, event hub, and scheduler.
// Every dataset lives in a DuckDB-readable snapshot, so an engine that cannot
// open is fatal rather than a degraded mode.
func New(st *store.Store, hub *events.Hub, sched *scheduler.Scheduler) (*Server, error) {
	// Spill directories live under the data directory and are swept at
	// startup (one backend per data directory, as with its SQLite database).
	tempRoot := filepath.Join(st.Dir(), "tmp")
	if err := duckdb.SweepTempRoot(tempRoot); err != nil {
		log.Printf("server: clean temporary directory: %v", err)
	}
	dk, err := duckdb.OpenIn("", tempRoot)
	if err != nil {
		return nil, fmt.Errorf("server: open engine: %w", err)
	}
	log.Printf("server: engine budget: %s", dk.Budget())

	s := &Server{
		store:     st,
		hub:       hub,
		sched:     sched,
		mux:       http.NewServeMux(),
		datasets:  make(map[string]*domain.Dataset),
		snapshots: make(map[string]snapshotEntry),
		duckDB:    dk,
	}
	s.assist.keys = assist.Keychain{}
	s.assist.newProvider = assist.New
	s.recoverOrphanedRuns()
	s.registerSchedulerEvents()
	s.registerRoutes()
	return s, nil
}

// interruptedRunMessage marks runs a previous backend left unfinished.
const interruptedRunMessage = "interrupted: Refinery stopped before this run finished; no output was recorded for it"

// recoverOrphanedRuns fails runs still recorded as pending or running. Each
// data directory has a single writer, so at startup no job can own them.
func (s *Server) recoverOrphanedRuns() {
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
	s.hub.Publish(eventType, payload)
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
// the oldest entries beyond maxDatasetCacheSize.
func (s *Server) cacheDataset(ds *domain.Dataset) {
	meta := datasetSummary(ds)
	s.datasetMu.Lock()
	defer s.datasetMu.Unlock()
	if _, exists := s.datasets[ds.ID]; !exists {
		s.datasetKeys = append(s.datasetKeys, ds.ID)
	}
	s.datasets[ds.ID] = &meta
	for len(s.datasetKeys) > maxDatasetCacheSize {
		delete(s.datasets, s.datasetKeys[0])
		s.datasetKeys = s.datasetKeys[1:]
	}
}

func (s *Server) removeDataset(id string) {
	s.datasetMu.Lock()
	defer s.datasetMu.Unlock()
	delete(s.datasets, id)
	s.datasetKeys = slices.DeleteFunc(s.datasetKeys, func(k string) bool { return k == id })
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

// restoreDataset caches a dataset's metadata after checking that DuckDB can
// open its immutable Parquet snapshot. A missing or corrupt snapshot is an
// error, never an empty table.
func (s *Server) restoreDataset(ctx context.Context, id string) error {
	meta, err := s.store.GetDataset(id)
	if err != nil {
		return err
	}
	if meta.SnapshotPath == "" {
		return fmt.Errorf("dataset %q has no snapshot", id)
	}
	view := "restore_" + strings.ReplaceAll(uuid.New().String(), "-", "_")
	if err := s.duckDB.OpenParquetView(ctx, meta.SnapshotPath, view); err != nil {
		return err
	}
	_ = s.duckDB.DropView(context.Background(), view)
	s.cacheDataset(meta)
	return nil
}

// Serve binds to a random loopback port, prints the launch token and port to
// stdout for the Tauri shell, and serves authenticated requests only. It shuts
// down gracefully when ctx is cancelled: in-flight requests get
// operationTimeout to finish.
//
// There is deliberately no CORS support: the webview reaches HTTP only through
// the Rust proxy (no Origin), so no browser origin needs cross-origin access.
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
	s.cancelAssistJobs()
	return s.duckDB.Close()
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

// writeLookupError reports a missing record as 404 and any other storage
// failure as a generic 500.
func (s *Server) writeLookupError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	s.internalError(w, err)
}

const maxRequestBodyBytes = 4 << 20 // 4 MiB

// readBody decodes a JSON request body into v.
func readBody(w http.ResponseWriter, r *http.Request, v interface{}) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(v)
}
