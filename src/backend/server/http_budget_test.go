package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"datamancer/src/backend/domain"
)

const (
	admissionTestTimeout = 5 * time.Second
	admissionTestToken   = "local-test-token"
	admissionTestPort    = 8080
)

// Hold both heavy slots in real import handlers, then check that only callers
// with the launch token can read the run and cancel the scheduler job.
func TestRunControlsRespondWithHeavyBudgetFull(t *testing.T) {
	s, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "metadata.db"))
	t.Cleanup(s.sched.Close)
	wf := &domain.Workflow{Name: "Run control budget"}
	if err := s.store.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	run := domain.Run{ID: "test-run", WorkflowID: wf.ID, Status: domain.RunStatusRunning, StartedAt: time.Now()}
	if err := s.store.SaveRun(&run); err != nil {
		t.Fatal(err)
	}
	s.sched.Submit(t.Context(), run.ID, func(ctx context.Context) error {
		<-ctx.Done()
		return s.finishUnsuccessfulRun(&run, domain.RunStatusCancelled, "cancelled")
	})

	handler := s.localHandler(admissionTestToken, admissionTestPort)
	holdHeavyRequest(t, handler, http.MethodPost, "/import")
	holdHeavyRequest(t, handler, http.MethodPost, "/import/preview")

	for _, test := range []struct {
		method, path string
		want         domain.RunStatus
	}{
		{http.MethodGet, "/runs/test-run", domain.RunStatusRunning},
		{http.MethodPost, "/runs/test-run/cancel", domain.RunStatusCancelled},
	} {
		denied := admissionRequest(t, handler, test.method, test.path, false)
		if denied.Code != http.StatusUnauthorized {
			t.Fatalf("unauthenticated %s %s: got %d %s", test.method, test.path, denied.Code, denied.Body)
		}
		rec := admissionRequest(t, handler, test.method, test.path, true)
		var got domain.Run
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.ID != "test-run" || got.Status != test.want {
			t.Fatalf("%s %s: want %s, got %d %s", test.method, test.path, test.want, rec.Code, rec.Body)
		}
	}
}

// Hold an inbox mutation in its handler. With no spare heavy slot, every
// mutation of the same inbox must still return a retryable conflict; with one
// slot free, an unrelated inbox must be able to use it.
func TestBusyInboxRejectedBeforeHeavyAdmission(t *testing.T) {
	// These routes only need a store if they get beyond body decoding.
	s := &Server{mux: http.NewServeMux()}
	s.registerRoutes()
	handler := s.localHandler(admissionTestToken, admissionTestPort)
	base := "/workflows/busy/automation"
	holdHeavyRequest(t, handler, http.MethodPut, base)
	contended := admissionRequest(t, handler, http.MethodPost, base+"/run", true)
	if contended.Code != http.StatusConflict {
		t.Fatalf("same inbox did not report contention: %d %s", contended.Code, contended.Body)
	}
	unrelated := admissionRequest(t, handler, http.MethodPut, "/workflows/other/automation", true)
	if unrelated.Code != http.StatusBadRequest || !strings.Contains(unrelated.Body.String(), "invalid body") {
		t.Fatalf("unrelated inbox did not reach its handler: %d %s", unrelated.Code, unrelated.Body)
	}
	holdHeavyRequest(t, handler, http.MethodPost, "/import")

	for _, test := range []struct{ method, path string }{
		{http.MethodPut, base},
		{http.MethodDelete, base},
		{http.MethodPost, base + "/run"},
		{http.MethodPost, base + "/jobs/job/retry"},
	} {
		rec := admissionRequest(t, handler, test.method, test.path, true)
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "inbox is busy; retry") {
			t.Fatalf("%s %s: want inbox conflict, got %d %s", test.method, test.path, rec.Code, rec.Body)
		}
	}
}

func admissionRequest(t *testing.T, handler http.Handler, method, path string, authorized bool) *httptest.ResponseRecorder {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), admissionTestTimeout)
	defer cancel()
	req := httptest.NewRequestWithContext(ctx, method, "http://127.0.0.1:8080"+path, nil)
	if authorized {
		req.Header.Set("Authorization", "Bearer "+admissionTestToken)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

// A body-read barrier proves the route entered its handler and occupied a slot
// without relying on sleeps or running DuckDB work.
func holdHeavyRequest(t *testing.T, handler http.Handler, method, path string) {
	t.Helper()
	entered, done := make(chan struct{}), make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())
	var once sync.Once
	body := admissionBody(func([]byte) (int, error) {
		once.Do(func() { close(entered) })
		<-ctx.Done()
		return 0, io.EOF
	})
	req := httptest.NewRequestWithContext(ctx, method, "http://127.0.0.1:8080"+path, body)
	req.Header.Set("Authorization", "Bearer "+admissionTestToken)
	go func() {
		defer close(done)
		handler.ServeHTTP(httptest.NewRecorder(), req)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(admissionTestTimeout):
			t.Errorf("%s %s did not release its slot", method, path)
		}
	})
	select {
	case <-entered:
	case <-time.After(admissionTestTimeout):
		t.Fatalf("%s %s never entered its handler", method, path)
	}
}

type admissionBody func([]byte) (int, error)

func (b admissionBody) Read(p []byte) (int, error) { return b(p) }
