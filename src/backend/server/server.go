// Package server runs the HTTP IPC server that the Tauri shell calls.
// It binds to an OS-assigned port and prints "PORT=<n>" to stdout so the
// Tauri sidecar driver can discover it.
package server

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"refinery/src/backend/dag"
	"refinery/src/backend/domain"
	"refinery/src/backend/events"
	runtimepkg "refinery/src/backend/runtime"
	"refinery/src/backend/scheduler"
	"refinery/src/backend/store"
)

const maxDatasetCacheSize = 20

// revertSnapshotTTL is the window during which an undo revert is available.
const revertSnapshotTTL = 5 * time.Minute

type snapshotEntry struct {
	dataset   *domain.Dataset
	expiresAt time.Time
}

// Server holds the HTTP mux and shared application dependencies.
type Server struct {
	store      *store.Store
	hub        *events.Hub
	sched      *scheduler.Scheduler
	graphSvc   *dag.GraphService
	runtimeReg *runtimepkg.Registry
	mux        *http.ServeMux
	datasetMu  sync.RWMutex
	// datasets is an in-memory cache of loaded datasets, keyed by dataset ID.
	datasets    map[string]*domain.Dataset
	datasetKeys []string // insertion order for FIFO eviction
	// snapshots holds pre-commit dataset snapshots keyed by "datasetId:stepId".
	snapshotMu sync.Mutex
	snapshots  map[string]snapshotEntry
}

// New creates a Server wired to the given store, event hub, and scheduler.
func New(st *store.Store, hub *events.Hub, sched *scheduler.Scheduler) *Server {
	reg := runtimepkg.NewRegistry()
	reg.Register(string(domain.RuntimeDeno), runtimepkg.NewDenoAdapter())

	s := &Server{
		store:      st,
		hub:        hub,
		sched:      sched,
		graphSvc:   dag.NewGraphService(st),
		runtimeReg: reg,
		mux:        http.NewServeMux(),
		datasets:   make(map[string]*domain.Dataset),
		snapshots:  make(map[string]snapshotEntry),
	}
	s.registerSchedulerEvents()
	s.registerRoutes()
	return s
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

func (s *Server) cacheDataset(ds *domain.Dataset) {
	s.datasetMu.Lock()
	defer s.datasetMu.Unlock()
	if _, exists := s.datasets[ds.ID]; !exists {
		s.datasetKeys = append(s.datasetKeys, ds.ID)
		if len(s.datasetKeys) > maxDatasetCacheSize {
			oldest := s.datasetKeys[0]
			s.datasetKeys = s.datasetKeys[1:]
			delete(s.datasets, oldest)
		}
	}
	s.datasets[ds.ID] = ds
}

func (s *Server) getDataset(id string) (*domain.Dataset, bool) {
	s.datasetMu.RLock()
	defer s.datasetMu.RUnlock()
	ds, ok := s.datasets[id]
	return ds, ok
}

func (s *Server) removeDataset(id string) {
	s.datasetMu.Lock()
	defer s.datasetMu.Unlock()
	delete(s.datasets, id)
	for i, k := range s.datasetKeys {
		if k == id {
			s.datasetKeys = append(s.datasetKeys[:i], s.datasetKeys[i+1:]...)
			break
		}
	}
}

// storeSnapshot saves a pre-commit snapshot for a (datasetId, stepId) pair.
func (s *Server) storeSnapshot(datasetID, stepID string, ds *domain.Dataset) {
	// Deep-copy the dataset for the snapshot.
	copy := *ds
	rows := make([]domain.Row, len(ds.Rows))
	for i, r := range ds.Rows {
		nr := make(domain.Row, len(r))
		for k, v := range r {
			nr[k] = v
		}
		rows[i] = nr
	}
	copy.Rows = rows
	s.snapshotMu.Lock()
	defer s.snapshotMu.Unlock()
	s.snapshots[datasetID+":"+stepID] = snapshotEntry{dataset: &copy, expiresAt: time.Now().Add(revertSnapshotTTL)}
}

// getSnapshot retrieves a valid snapshot for a (datasetId, stepId) pair.
func (s *Server) getSnapshot(datasetID, stepID string) (*domain.Dataset, bool) {
	s.snapshotMu.Lock()
	defer s.snapshotMu.Unlock()
	entry, ok := s.snapshots[datasetID+":"+stepID]
	if !ok || time.Now().After(entry.expiresAt) {
		return nil, false
	}
	return entry.dataset, true
}

// Start binds to a random available port, prints the port to stdout, and serves.
func (s *Server) Start() error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("server: listen: %w", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	// Signal port to Tauri sidecar driver.
	fmt.Fprintf(os.Stdout, "PORT=%d\n", port)

	return http.Serve(ln, corsMiddleware(s.mux))
}

// isTrustedOrigin reports whether origin is an allowed CORS origin.
func isTrustedOrigin(origin string) bool {
	return origin == "tauri://localhost" ||
		strings.HasPrefix(origin, "http://localhost:")
}

// corsMiddleware sets CORS headers only for trusted origins and blocks
// untrusted preflight requests with 403.
func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && isTrustedOrigin(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		}
		if r.Method == http.MethodOptions {
			if origin == "" || !isTrustedOrigin(origin) {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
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
