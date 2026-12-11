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
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"refinery/src/backend/dag"
	"refinery/src/backend/domain"
	"refinery/src/backend/duckdb"
	"refinery/src/backend/events"
	"refinery/src/backend/importer"
	runtimepkg "refinery/src/backend/runtime"
	"refinery/src/backend/scheduler"
	"refinery/src/backend/store"
)

const maxDatasetCacheSize = 20
const maxDatasetCacheWeight = 128 << 20 // Conservative estimate, not a process RSS ceiling.

// revertSnapshotTTL is the window during which an undo revert is available.
const revertSnapshotTTL = 5 * time.Minute

type snapshotEntry struct {
	dataset   *domain.Dataset
	expiresAt time.Time
	weight    int64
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
	datasets     map[string]*domain.Dataset
	datasetKeys  []string // insertion order for FIFO eviction
	cacheWeights map[string]int64
	cacheWeight  int64
	// snapshots holds pre-commit dataset snapshots keyed by "datasetId:stepId".
	snapshotMu sync.Mutex
	snapshots  map[string]snapshotEntry
	// duckDB runs disk-backed CSV/Parquet work with a shared memory/spill budget.
	duckDB *duckdb.Store
	// csvTables maps dataset ID → DuckDB table name for lazily-paged datasets.
	csvTables  map[string]string
	csvTableMu sync.RWMutex
}

// New creates a Server wired to the given store, event hub, and scheduler.
func New(st *store.Store, hub *events.Hub, sched *scheduler.Scheduler) *Server {
	reg := runtimepkg.NewRegistry()
	reg.Register(string(domain.RuntimeDeno), runtimepkg.NewDenoAdapter())

	dk, dkErr := duckdb.Open("")
	if dkErr != nil {
		log.Printf("server: open duckdb (large-file support disabled): %v", dkErr)
	}

	if dk != nil {
		reg.Register(string(domain.RuntimeDuckDB), runtimepkg.NewDuckDBAdapter(dk))
	}

	s := &Server{
		store:      st,
		hub:        hub,
		sched:      sched,
		graphSvc:   dag.NewGraphService(st),
		runtimeReg: reg,
		mux:        http.NewServeMux(),
		datasets:   make(map[string]*domain.Dataset),
		snapshots:  make(map[string]snapshotEntry),
		duckDB:     dk,
		csvTables:  make(map[string]string),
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

func datasetWeight(ds *domain.Dataset) int64 {
	var weight int64
	for _, row := range ds.Rows {
		encoded, _ := json.Marshal(row)
		weight += int64(len(encoded) + 128 + len(row)*64)
	}
	return weight
}

func (s *Server) cacheDataset(ds *domain.Dataset) {
	weight := datasetWeight(ds)
	var evicted []string
	s.datasetMu.Lock()
	if s.cacheWeights == nil {
		s.cacheWeights = make(map[string]int64)
	}
	if _, exists := s.datasets[ds.ID]; !exists {
		s.datasetKeys = append(s.datasetKeys, ds.ID)
	}
	s.cacheWeight += weight - s.cacheWeights[ds.ID]
	s.cacheWeights[ds.ID] = weight
	s.datasets[ds.ID] = ds
	for len(s.datasetKeys) > 1 && (len(s.datasetKeys) > maxDatasetCacheSize || s.cacheWeight > maxDatasetCacheWeight) {
		id := s.datasetKeys[0]
		s.datasetKeys = s.datasetKeys[1:]
		s.cacheWeight -= s.cacheWeights[id]
		delete(s.cacheWeights, id)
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

func (s *Server) getDataset(id string) (*domain.Dataset, bool) {
	s.datasetMu.RLock()
	defer s.datasetMu.RUnlock()
	ds, ok := s.datasets[id]
	return ds, ok
}

func (s *Server) removeDataset(id string) {
	s.datasetMu.Lock()
	delete(s.datasets, id)
	s.cacheWeight -= s.cacheWeights[id]
	delete(s.cacheWeights, id)
	for i, k := range s.datasetKeys {
		if k == id {
			s.datasetKeys = append(s.datasetKeys[:i], s.datasetKeys[i+1:]...)
			break
		}
	}
	s.datasetMu.Unlock()
	s.dropCSVTable(id)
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
	if s.snapshots == nil {
		s.snapshots = make(map[string]snapshotEntry)
	}
	now := time.Now()
	for key, entry := range s.snapshots {
		if now.After(entry.expiresAt) {
			delete(s.snapshots, key)
		}
	}
	s.snapshots[datasetID+":"+stepID] = snapshotEntry{dataset: &copy, expiresAt: now.Add(revertSnapshotTTL), weight: datasetWeight(&copy)}
	for {
		var total int64
		oldest := ""
		var expiry time.Time
		for key, entry := range s.snapshots {
			total += entry.weight
			if oldest == "" || entry.expiresAt.Before(expiry) {
				oldest, expiry = key, entry.expiresAt
			}
		}
		if len(s.snapshots) <= maxDatasetCacheSize && total <= maxDatasetCacheWeight {
			break
		}
		delete(s.snapshots, oldest)
	}
}

// getSnapshot retrieves a valid snapshot for a (datasetId, stepId) pair.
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
	copy := *entry.dataset
	copy.Rows = copyRows(entry.dataset.Rows)
	copy.Columns = copyColumns(entry.dataset.Columns)
	return &copy, true
}

// restoreDataset restores captured data, never silently replacing a snapshot
// with a newer source file. Legacy metadata-only imports are upgraded on first
// successful access; a missing/corrupt snapshot is an error, not an empty table.
func (s *Server) restoreDataset(ctx context.Context, id string) error {
	if s.store == nil {
		return fmt.Errorf("%w: %q", store.ErrDatasetNotFound, id)
	}
	meta, storedBytes, err := s.store.DatasetMetadata(id)
	if err != nil {
		return err
	}
	if meta.SnapshotPath != "" {
		if s.duckDB == nil {
			return fmt.Errorf("dataset %q requires DuckDB to restore its snapshot", id)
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
	if err := materializationShape(meta, 0); err != nil {
		return err
	}
	if storedBytes > maxGoValueBytes {
		return fmt.Errorf("%w: persisted row data exceeds 16 MiB", errMaterializationLimit)
	}
	meta, err = s.store.GetDataset(id)
	if err != nil {
		return err
	}
	if int64(len(meta.Rows)) == meta.RowCount {
		s.cacheDataset(meta)
		return nil
	}
	if meta.Source.Type == "" {
		return fmt.Errorf("dataset %q has no persisted rows or source", id)
	}
	ds, err := importer.ImportSource(ctx, meta.Source)
	if err != nil {
		return fmt.Errorf("restore legacy dataset %q: %w", id, err)
	}
	ds.ID = meta.ID
	ds.ProjectID = meta.ProjectID
	ds.Source = meta.Source
	ds.CreatedAt = meta.CreatedAt
	ds.SourceID = meta.SourceID
	ds.Meta = meta.Meta
	if err := s.persistDataset(ds); err != nil {
		return err
	}
	s.cacheDataset(ds)
	return nil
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

	return http.Serve(ln, corsMiddleware(withOperationBudget(s.mux)))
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
