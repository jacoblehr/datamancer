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

	"refinery/src/backend/domain"
	"refinery/src/backend/events"
	"refinery/src/backend/scheduler"
	"refinery/src/backend/store"
)

const maxDatasetCacheSize = 20

// Server holds the HTTP mux and shared application dependencies.
type Server struct {
	store     *store.Store
	hub       *events.Hub
	sched     *scheduler.Scheduler
	mux       *http.ServeMux
	datasetMu sync.RWMutex
	// datasets is an in-memory cache of loaded datasets, keyed by dataset ID.
	datasets    map[string]*domain.Dataset
	datasetKeys []string // insertion order for FIFO eviction
}

// New creates a Server wired to the given store, event hub, and scheduler.
func New(st *store.Store, hub *events.Hub, sched *scheduler.Scheduler) *Server {
	s := &Server{
		store:    st,
		hub:      hub,
		sched:    sched,
		mux:      http.NewServeMux(),
		datasets: make(map[string]*domain.Dataset),
	}
	s.registerRoutes()
	return s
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
