package server

import (
	"bytes"
	"context"
	"encoding/json"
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

func TestHandleUpdateRowUpdatesCellAndColumnMetadata(t *testing.T) {
	s := &Server{
		mux: http.NewServeMux(),
		datasets: map[string]*domain.Dataset{
			"ds-1": {
				ID:   "ds-1",
				Name: "sample",
				Columns: []domain.Column{
					{Name: "name", Type: domain.ColumnTypeString, UniqueCount: 2},
					{Name: "score", Type: domain.ColumnTypeInteger, UniqueCount: 2},
				},
				Rows: []domain.Row{
					{"name": "Ada", "score": 1},
					{"name": "Grace", "score": 2},
				},
				RowCount:  2,
				CreatedAt: time.Now(),
			},
		},
	}
	s.registerRoutes()

	body := bytes.NewBufferString(`{"column":"score","value":""}`)
	req := httptest.NewRequest(http.MethodPut, "/datasets/ds-1/rows/1", body)
	rec := httptest.NewRecorder()

	s.mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	var res struct {
		Dataset domain.Dataset `json:"dataset"`
		Row     domain.Row     `json:"row"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&res); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got := res.Row["score"]; got != nil {
		t.Fatalf("updated row score = %#v, want nil", got)
	}

	ds := s.datasets["ds-1"]
	if got := ds.Rows[1]["score"]; got != nil {
		t.Fatalf("cached score = %#v, want nil", got)
	}
	if got := ds.Columns[1].NullCount; got != 1 {
		t.Fatalf("score null count = %d, want 1", got)
	}
	if got := ds.Columns[1].UniqueCount; got != 1 {
		t.Fatalf("score unique count = %d, want 1", got)
	}
	if len(res.Dataset.Rows) != 0 {
		t.Fatalf("response dataset included %d rows, want metadata only", len(res.Dataset.Rows))
	}
}

func TestCORSMiddleware(t *testing.T) {
	handler := corsMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Trusted origin (Tauri production) gets CORS header
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Origin", "tauri://localhost")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "tauri://localhost" {
		t.Errorf("expected tauri://localhost, got %q", got)
	}

	// Untrusted origin gets no CORS header
	req2 := httptest.NewRequest("GET", "/", nil)
	req2.Header.Set("Origin", "https://evil.example.com")
	w2 := httptest.NewRecorder()
	handler.ServeHTTP(w2, req2)
	if got := w2.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("expected no ACAO header for untrusted origin, got %q", got)
	}

	// Untrusted preflight gets 403
	req3 := httptest.NewRequest("OPTIONS", "/", nil)
	req3.Header.Set("Origin", "https://evil.example.com")
	w3 := httptest.NewRecorder()
	handler.ServeHTTP(w3, req3)
	if w3.Code != http.StatusForbidden {
		t.Errorf("expected 403 for untrusted preflight, got %d", w3.Code)
	}

	// Localhost dev server is trusted
	req4 := httptest.NewRequest("GET", "/", nil)
	req4.Header.Set("Origin", "http://localhost:5173")
	w4 := httptest.NewRecorder()
	handler.ServeHTTP(w4, req4)
	if got := w4.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Errorf("expected http://localhost:5173, got %q", got)
	}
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
	_ = New(st, hub, sched)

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
	s := New(st, events.New(), scheduler.New())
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

func TestRevertTransform(t *testing.T) {
	original := &domain.Dataset{
		ID:   "ds-rev",
		Name: "before",
		Columns: []domain.Column{
			{Name: "val", Type: domain.ColumnTypeString},
		},
		Rows:      []domain.Row{{"val": "hello"}},
		RowCount:  1,
		CreatedAt: time.Now(),
	}
	s := &Server{
		mux:       http.NewServeMux(),
		datasets:  map[string]*domain.Dataset{"ds-rev": original},
		snapshots: make(map[string]snapshotEntry),
	}
	s.registerRoutes()

	// Commit a transform — should return a new dataset with uppercased value.
	commitBody := bytes.NewBufferString(`{"datasetId":"ds-rev","stepId":"step-1","spec":{"column":"val","op":"uppercase"}}`)
	commitReq := httptest.NewRequest(http.MethodPost, "/transform/commit", commitBody)
	commitRec := httptest.NewRecorder()
	s.mux.ServeHTTP(commitRec, commitReq)
	if commitRec.Code != http.StatusOK {
		t.Fatalf("commit status = %d, body = %s", commitRec.Code, commitRec.Body.String())
	}
	var committed domain.Dataset
	if err := json.NewDecoder(commitRec.Body).Decode(&committed); err != nil {
		t.Fatalf("decode commit response: %v", err)
	}

	// The returned dataset has a new ID; retrieve its rows from the cache to verify.
	newDS, ok := s.datasets[committed.ID]
	if !ok {
		t.Fatalf("committed dataset %q not found in cache", committed.ID)
	}
	if got := newDS.Rows[0]["val"]; got != "HELLO" {
		t.Fatalf("after commit val = %v, want HELLO", got)
	}

	// Revert — should return the pre-commit snapshot (original rows).
	revertBody := bytes.NewBufferString(`{"datasetId":"ds-rev","stepId":"step-1"}`)
	revertReq := httptest.NewRequest(http.MethodPost, "/transform/revert", revertBody)
	revertRec := httptest.NewRecorder()
	s.mux.ServeHTTP(revertRec, revertReq)
	if revertRec.Code != http.StatusOK {
		t.Fatalf("revert status = %d, body = %s", revertRec.Code, revertRec.Body.String())
	}

	// The reverted dataset should have the original row value.
	reverted, ok := s.datasets["ds-rev"]
	if !ok {
		t.Fatalf("reverted dataset 'ds-rev' not found in cache")
	}
	if got := reverted.Rows[0]["val"]; got != "hello" {
		t.Fatalf("after revert val = %v, want hello", got)
	}

	// A revert with no snapshot should return 410 Gone.
	noSnapBody := bytes.NewBufferString(`{"datasetId":"ds-rev","stepId":"nonexistent"}`)
	noSnapReq := httptest.NewRequest(http.MethodPost, "/transform/revert", noSnapBody)
	noSnapRec := httptest.NewRecorder()
	s.mux.ServeHTTP(noSnapRec, noSnapReq)
	if noSnapRec.Code != http.StatusGone {
		t.Fatalf("expected 410 for missing snapshot, got %d", noSnapRec.Code)
	}
}

func TestImportWorkflowBadJSON(t *testing.T) {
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
		bytes.NewBufferString(`{"filePath":"/tmp/refinery-nonexistent-workflow-99999.json"}`))
	rec2 := httptest.NewRecorder()
	s.mux.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing file, got %d", rec2.Code)
	}
}
