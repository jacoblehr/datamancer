package server

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"refinery/src/backend/domain"
	"refinery/src/backend/events"
	"refinery/src/backend/scheduler"
	"refinery/src/backend/store"

	"github.com/gorilla/websocket"
)

func openTestStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "refinery.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() }) //nolint:errcheck
	return st
}

// newTestServer starts a Server over st and closes its engine after the test.
func newTestServer(t *testing.T, st *store.Store, hub *events.Hub, sched *scheduler.Scheduler) *Server {
	t.Helper()
	s, err := New(st, hub, sched)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { s.Close() }) //nolint:errcheck
	return s
}

func waitForServerCondition(t *testing.T, timeout time.Duration, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition not met within timeout")
}

func TestReadBodySizeLimit(t *testing.T) {
	s := &Server{
		mux:      http.NewServeMux(),
		datasets: make(map[string]*domain.Dataset),
	}
	s.registerRoutes()

	// Build a body larger than the 4 MiB limit.
	oversized := bytes.Repeat([]byte("x"), int(maxRequestBodyBytes)+1)
	req := httptest.NewRequest(http.MethodPost, "/workflows", bytes.NewReader(oversized))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	s.mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for oversized body, got %d (body: %s)", rec.Code, rec.Body.String())
	}
}

func TestSchedulerStateChangesPublishAndPersistRunEvents(t *testing.T) {
	st := openTestStore(t)
	hub := events.New()
	sched := scheduler.New()
	newTestServer(t, st, hub, sched)

	wsServer := httptest.NewServer(hub)
	defer wsServer.Close()
	header := http.Header{}
	header.Set("Origin", "tauri://localhost")
	conn, _, err := websocket.DefaultDialer.Dial("ws"+wsServer.URL[len("http"):], header)
	if err != nil {
		t.Fatalf("dial websocket: %v", err)
	}
	defer conn.Close() //nolint:errcheck

	runID := "run-events"
	job, err := sched.Submit(scheduler.QueueLocalTransform, func(_ context.Context) error {
		return nil
	}, scheduler.WithIDs(runID, "wf-events", "node-events"))
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}

	seenStarted := false
	seenCompleted := false
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && (!seenStarted || !seenCompleted) {
		conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond)) //nolint:errcheck
		var ev struct {
			Type    string                 `json:"type"`
			Payload map[string]interface{} `json:"payload"`
		}
		if err := conn.ReadJSON(&ev); err != nil {
			continue
		}
		if ev.Payload["runId"] != runID {
			continue
		}
		if ev.Type == "run.started" {
			seenStarted = true
		}
		if ev.Type == "run.completed" {
			seenCompleted = true
		}
	}
	if !seenStarted || !seenCompleted {
		t.Fatalf("websocket events: started=%v completed=%v", seenStarted, seenCompleted)
	}

	waitForServerCondition(t, 2*time.Second, func() bool {
		got, ok := sched.GetJob(job.ID)
		return ok && got.State == scheduler.JobStateDone
	})
	waitForServerCondition(t, 2*time.Second, func() bool {
		saved, err := st.ListExecutionEvents(runID)
		if err != nil {
			t.Fatalf("ListExecutionEvents: %v", err)
		}
		hasStarted := false
		hasCompleted := false
		for _, ev := range saved {
			if ev["type"] == "run.started" {
				hasStarted = true
			}
			if ev["type"] == "run.completed" {
				hasCompleted = true
			}
		}
		return hasStarted && hasCompleted
	})
}

func TestHandleCancelRunRequiresScheduledJob(t *testing.T) {
	st := openTestStore(t)
	s := newTestServer(t, st, events.New(), scheduler.New())
	run := &domain.Run{
		ID:         "run-no-job",
		WorkflowID: "wf-1",
		Status:     domain.RunStatusRunning,
		Phase:      domain.RunPhaseExecute,
		StartedAt:  time.Now(),
	}
	if err := st.SaveRun(run); err != nil {
		t.Fatalf("SaveRun: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/runs/run-no-job/cancel", nil)
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409, body = %s", rec.Code, rec.Body.String())
	}

	got, err := st.GetRun("run-no-job")
	if err != nil {
		t.Fatalf("GetRun: %v", err)
	}
	if got.Status != domain.RunStatusRunning {
		t.Fatalf("run status = %q, want running", got.Status)
	}
}

// Commit then revert returns the input dataset (metadata only: its snapshot
// is immutable and durable).
func TestRevertTransform(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	ds := importLifecycleCSV(t, s, dir)
	var committed domain.Dataset
	lifecycleRequest(t, s, http.MethodPost, "/transform/commit", map[string]any{
		"datasetId": ds.ID, "stepId": "step-1", "spec": domain.TransformSpec{Column: "name", Op: domain.OpUpperCase},
	}, &committed)
	if committed.ID == ds.ID || committed.SnapshotPath == "" {
		t.Fatalf("commit: %+v", committed)
	}
	var reverted domain.Dataset
	lifecycleRequest(t, s, http.MethodPost, "/transform/revert", map[string]any{"datasetId": ds.ID, "stepId": "step-1"}, &reverted)
	if reverted.ID != ds.ID || reverted.SnapshotPath != ds.SnapshotPath || len(reverted.Rows) != 0 {
		t.Fatalf("revert: %+v", reverted)
	}
	page := lifecycleRows(t, s, reverted.ID)
	if len(page.Rows) != 3 || page.Rows[0]["name"] != " Alice " {
		t.Fatalf("reverted rows: %+v", page.Rows)
	}
}

func TestImportWorkflowMissingFile(t *testing.T) {
	s := &Server{
		mux:       http.NewServeMux(),
		datasets:  make(map[string]*domain.Dataset),
		snapshots: make(map[string]snapshotEntry),
	}
	s.registerRoutes()

	// Missing filePath → 400.
	req := httptest.NewRequest(http.MethodPost, "/workflows/import", bytes.NewBufferString(`{}`))
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing filePath, got %d", rec.Code)
	}

	// Non-existent file path → 400.
	req2 := httptest.NewRequest(http.MethodPost, "/workflows/import",
		bytes.NewBufferString(`{"filePath":"/tmp/refinery-nonexistent-workflow-99999.yaml"}`))
	rec2 := httptest.NewRecorder()
	s.mux.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing file, got %d", rec2.Code)
	}
}
