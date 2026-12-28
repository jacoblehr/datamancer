package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"datamancer/src/backend/domain"

	"github.com/google/uuid"
)

func startRun(s *Server, datasetID string) *httptest.ResponseRecorder {
	body := `{"inputFiles":{"main":"` + datasetID + `"}}`
	req := httptest.NewRequest(http.MethodPost, "/workflows/wf/run", strings.NewReader(body))
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, req)
	return rec
}

func assertRunRefused(t *testing.T, s *Server, rec *httptest.ResponseRecorder, datasetID string) {
	t.Helper()
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "dataset not found") || !strings.Contains(rec.Body.String(), datasetID) {
		t.Fatalf("status %d, body %s; want 404 naming dataset %s", rec.Code, rec.Body, datasetID)
	}
	runs, err := s.store.ListAllRuns()
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 0 {
		t.Fatalf("refused start saved %d run(s)", len(runs))
	}
}

func TestStartRunRefusesDeletedDataset(t *testing.T) {
	s, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "metadata.db"))
	if err := s.store.SaveWorkflow(&domain.Workflow{ID: "wf", Name: "Monthly close"}); err != nil {
		t.Fatal(err)
	}
	id := uuid.NewString()
	assertRunRefused(t, s, startRun(s, id), id)
}

// TestStartRunWaitsForDatasetDelete holds the lock as a delete does, removes
// the dataset while the start is in flight, and expects the start to see that.
func TestStartRunWaitsForDatasetDelete(t *testing.T) {
	s, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "metadata.db"))
	if err := s.store.SaveWorkflow(&domain.Workflow{ID: "wf", Name: "Monthly close"}); err != nil {
		t.Fatal(err)
	}
	id := uuid.NewString()
	if err := s.store.SaveDataset(&domain.Dataset{ID: id, Name: "Customers"}); err != nil {
		t.Fatal(err)
	}
	s.snapshotWork.Lock()
	response := make(chan *httptest.ResponseRecorder, 1)
	go func() { response <- startRun(s, id) }()
	select {
	case rec := <-response:
		s.snapshotWork.Unlock()
		t.Fatalf("start answered during a delete: %d %s", rec.Code, rec.Body)
	case <-time.After(100 * time.Millisecond):
	}
	err := s.store.DeleteDataset(id)
	s.snapshotWork.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	assertRunRefused(t, s, <-response, id)
}

// TestRunInputMetadataNamesMissingDataset covers starts that skip the HTTP
// check, such as an inbox run with a deleted reference dataset.
func TestRunInputMetadataNamesMissingDataset(t *testing.T) {
	s, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "metadata.db"))
	id := uuid.NewString()
	_, err := s.runInputMetadata(context.Background(), id)
	if err == nil || !strings.Contains(err.Error(), "dataset not found") || !strings.Contains(err.Error(), id) {
		t.Fatalf("error %v; want dataset %s named as missing", err, id)
	}
}
