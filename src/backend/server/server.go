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
	"sync"
	"time"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/duckdb"
	"datamancer/src/backend/events"
	"datamancer/src/backend/recipe"
	"datamancer/src/backend/scheduler"
	"datamancer/src/backend/store"
)

// Server holds the HTTP mux and shared application dependencies.
type Server struct {
	store *store.Store
	hub   *events.Hub
	sched *scheduler.Scheduler
	mux   *http.ServeMux
	// snapshotWork allows concurrent imports, commits and runs, but excludes
	// cleanup, backup and explicit deletion until their file and metadata
	// changes are complete. It coordinates one backend per data directory.
	snapshotWork sync.RWMutex
	// datasetRefs makes "check a run's datasets and save it" one step against
	// deleting a dataset. It is held only around those, never for a backup or
	// a whole cleanup, so a run start does not wait for either.
	datasetRefs sync.Mutex
	// startClaims holds the inputs of runs started while a cleanup is running,
	// which its plan may not have seen. Nil otherwise; guarded by datasetRefs.
	startClaims map[string]bool
	// duckDB runs disk-backed CSV/Parquet work with a shared memory/spill budget.
	duckDB            *duckdb.Store
	automationLocks   automationLocks
	inboxJobTimeLimit time.Duration
	workflowLifecycle workflowLifecycle
	// publishing admits one Publish output at a time.
	publishing sync.Mutex
}

// New creates a Server wired to the given store and event hub.
// Every dataset lives in a DuckDB-readable snapshot, so an engine that cannot
// open is fatal rather than a degraded mode.
func New(st *store.Store, hub *events.Hub) (*Server, error) {
	// Spill directories live under the data directory and are swept at
	// startup (one backend per data directory, as with its SQLite database).
	if err := checkOwnedDirs(st.Dir()); err != nil {
		return nil, fmt.Errorf("server: %w", err)
	}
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
		store:             st,
		hub:               hub,
		mux:               http.NewServeMux(),
		duckDB:            dk,
		inboxJobTimeLimit: defaultInboxJobTimeLimit,
	}
	s.sched = scheduler.New(s.publishRunStop)
	s.recoverOrphanedRuns()
	s.ensureProjectRoots()
	s.registerRoutes()
	return s, nil
}

// interruptedRunMessage marks runs a previous backend left unfinished.
const interruptedRunMessage = "interrupted: Datamancer stopped before this run finished; no output was recorded for it"

// recoverOrphanedRuns fails runs still recorded as pending or running. Each
// data directory has a single writer, so at startup no job can own them.
func (s *Server) recoverOrphanedRuns() {
	runs, err := s.store.ListUnfinishedRuns()
	if err != nil {
		log.Printf("server: list unfinished runs: %v", err)
		return
	}
	for _, run := range runs {
		if err := s.finishUnsuccessfulRun(run, domain.RunStatusFailed, interruptedRunMessage); err != nil {
			log.Printf("server: mark run %s interrupted: %v", run.ID, err)
		}
	}
}

// publishRunStop tells the UI's live run log why a run stopped early; run
// records carry everything else.
func (s *Server) publishRunStop(runID string, err error) {
	switch {
	case err == nil:
		return
	case errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded):
		s.hub.Publish("run.progress", events.RunProgressPayload{RunID: runID, Phase: "cancelled", Message: "run cancelled"})
	default:
		s.hub.Publish("run.progress", events.RunProgressPayload{RunID: runID, Phase: "failed", Message: err.Error()})
	}
}

// dataset loads a dataset's metadata. Every dataset lives in an immutable
// Parquet snapshot, so one whose snapshot is gone is an error, never an empty
// table.
func (s *Server) dataset(id string) (*domain.Dataset, error) {
	ds, err := s.store.GetDataset(id)
	if err != nil {
		return nil, err
	}
	if ds.SnapshotPath == "" {
		return nil, fmt.Errorf("dataset %q has no snapshot", id)
	}
	if _, err := os.Stat(ds.SnapshotPath); err != nil {
		return nil, fmt.Errorf("dataset %q snapshot: %w", id, err)
	}
	return ds, nil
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

	srv := &http.Server{Handler: s.localHandler(token, port), ReadHeaderTimeout: 30 * time.Second}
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

// localHandler authenticates before routing, inbox locks, and budget admission.
func (s *Server) localHandler(token string, port int) http.Handler {
	return withLocalAuth(token, port, s.mux)
}

// Close cancels and drains workflow and inbox work before releasing DuckDB.
func (s *Server) Close() error {
	s.workflowLifecycle.close()
	s.sched.Close()
	return s.duckDB.Close()
}

// writeJSON marshals v to JSON, then writes the response.
// Marshalling first ensures encoding errors don't produce a partial response
// body with an already-committed 200 status line.
// fingerprintWorkflows sets each workflow's current recipe fingerprint, so
// every workflow response can be compared with its runs' provenance.
func fingerprintWorkflows(v any) {
	switch t := v.(type) {
	case *domain.Workflow:
		if t != nil {
			t.RecipeSHA256 = recipe.Fingerprint(t)
		}
	case []*domain.Workflow:
		for _, wf := range t {
			fingerprintWorkflows(wf)
		}
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	fingerprintWorkflows(v)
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
func readBody(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(v)
}
