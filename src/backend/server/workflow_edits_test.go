package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"refinery/src/backend/domain"
	"refinery/src/backend/store"
)

func TestWorkflowEditPreservesChangesMadeWhileReadingRequest(t *testing.T) {
	s, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "metadata.db"))
	var original domain.Workflow
	lifecycleRequest(t, s, http.MethodPost, "/workflows", map[string]any{"name": "Orders"}, &original)
	url := "/workflows/" + original.ID

	// Reproduces the lost update: the old handler loaded the workflow before
	// reading its request body, so it would save a stale copy after the step edit.
	finish := startHeldWorkflowEdit(t, s, url, `{"name":"Renamed","version":1}`)
	lifecycleRequest(t, s, http.MethodPost, url+"/steps", map[string]any{
		"name": "Trim name", "type": "transform", "config": map[string]any{"op": "trim", "column": "name"},
	}, nil)
	if got := finish(); got.Code != http.StatusOK {
		t.Fatalf("rename status = %d, body = %s", got.Code, got.Body)
	}

	var current domain.Workflow
	lifecycleRequest(t, s, http.MethodGet, url, nil, &current)
	if current.Name != "Renamed" || len(current.Steps) != 1 || current.Version != 3 {
		t.Fatalf("edit lost a concurrent change or reused a version: %+v", current)
	}
	var versions []store.WorkflowVersion
	lifecycleRequest(t, s, http.MethodGet, url+"/versions", nil, &versions)
	if len(versions) != 3 || versions[1].Name != "Orders" || versions[1].StepCount != 1 {
		t.Fatalf("unexpected version history: %+v", versions)
	}
}

func TestWorkflowEditDoesNotRecreateDeletedWorkflow(t *testing.T) {
	s, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "metadata.db"))
	var wf domain.Workflow
	lifecycleRequest(t, s, http.MethodPost, "/workflows", map[string]any{"name": "Orders"}, &wf)
	url := "/workflows/" + wf.ID
	finish := startHeldWorkflowEdit(t, s, url, `{"name":"Stale"}`)
	lifecycleRequest(t, s, http.MethodDelete, url, nil, nil)
	if got := finish(); got.Code != http.StatusNotFound {
		t.Fatalf("stale edit status = %d, body = %s", got.Code, got.Body)
	}
	if _, err := s.store.GetWorkflow(wf.ID); err == nil {
		t.Fatal("stale edit recreated the workflow")
	}
}

type heldEditBody struct {
	reader  io.Reader
	started chan struct{}
	release chan struct{}
}

func (b *heldEditBody) Read(p []byte) (int, error) {
	if b.started != nil {
		close(b.started)
		b.started = nil
		<-b.release
	}
	return b.reader.Read(p)
}

func startHeldWorkflowEdit(t *testing.T, s *Server, url, payload string) func() *httptest.ResponseRecorder {
	t.Helper()
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	body := &heldEditBody{reader: strings.NewReader(payload), started: started, release: release}
	res := httptest.NewRecorder()
	go func() {
		defer close(done)
		s.mux.ServeHTTP(res, httptest.NewRequest(http.MethodPut, url, body))
	}()
	finish := func() *httptest.ResponseRecorder {
		select {
		case <-release:
		default:
			close(release)
		}
		<-done
		return res
	}
	t.Cleanup(func() { finish() })
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("workflow edit did not start reading its request")
	}
	return finish
}
