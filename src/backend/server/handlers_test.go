package server

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/events"
	"datamancer/src/backend/store"

	"github.com/gorilla/websocket"
)

func openTestStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "datamancer.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() }) //nolint:errcheck
	return st
}

// newTestServer starts a Server over st and closes its engine after the test.
func newTestServer(t *testing.T, st *store.Store, hub *events.Hub) *Server {
	t.Helper()
	s, err := New(st, hub)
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
		mux: http.NewServeMux(),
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

func TestFailedJobsPublishTheirReasonToTheRunLog(t *testing.T) {
	st := openTestStore(t)
	hub := events.New()
	s := newTestServer(t, st, hub)

	wsServer := httptest.NewServer(hub)
	defer wsServer.Close()
	header := http.Header{}
	header.Set("Origin", "tauri://localhost")
	conn, _, err := websocket.DefaultDialer.Dial("ws"+wsServer.URL[len("http"):], header)
	if err != nil {
		t.Fatalf("dial websocket: %v", err)
	}
	defer conn.Close() //nolint:errcheck

	type event struct {
		Type    string         `json:"type"`
		Payload map[string]any `json:"payload"`
	}
	// One reader without a read deadline: a timed-out connection cannot be read again.
	received := make(chan event, 64)
	go func() {
		defer close(received)
		for {
			var ev event
			if conn.ReadJSON(&ev) != nil {
				return
			}
			select {
			case received <- ev:
			default:
			}
		}
	}()
	// Dial returns before the hub has registered the client, so an event published
	// at once can be lost. Probe until one arrives before submitting the job.
	deadline := time.After(10 * time.Second)
	probe := time.NewTicker(10 * time.Millisecond)
	defer probe.Stop()
	for subscribed := false; !subscribed; {
		select {
		case <-probe.C:
			hub.Publish("test.subscribed", nil)
		case <-received:
			subscribed = true
		case <-deadline:
			t.Fatal("websocket client never subscribed")
		}
	}

	runID := "run-events"
	s.sched.Submit(context.Background(), runID, func(context.Context) error {
		return errors.New("disk full")
	})

	for {
		select {
		case ev, open := <-received:
			if !open {
				t.Fatal("websocket closed before the failed job's event")
			}
			if ev.Type == "run.progress" && ev.Payload["runId"] == runID {
				if ev.Payload["phase"] != "failed" || ev.Payload["message"] != "disk full" {
					t.Fatalf("progress payload = %v", ev.Payload)
				}
				return
			}
		case <-deadline:
			t.Fatal("no run.progress event for the failed job")
		}
	}
}

func TestHandleCancelRunRequiresScheduledJob(t *testing.T) {
	st := openTestStore(t)
	s := newTestServer(t, st, events.New())
	run := &domain.Run{
		ID:         "run-no-job",
		WorkflowID: "wf-1",
		Status:     domain.RunStatusRunning,
		Phase:      domain.RunPhaseExecute,
		StartedAt:  time.Now(),
	}
	saveWorkflowFixtures(t, st, run.WorkflowID)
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
func TestImportWorkflowMissingFile(t *testing.T) {
	s := &Server{
		mux: http.NewServeMux(),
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
		bytes.NewBufferString(`{"filePath":"/tmp/datamancer-nonexistent-workflow-99999.yaml"}`))
	rec2 := httptest.NewRecorder()
	s.mux.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing file, got %d", rec2.Code)
	}
}
