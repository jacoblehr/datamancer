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

// startRunServer has workflow "wf" and one dataset, whose ID it returns.
func startRunServer(t *testing.T) (*Server, string) {
	t.Helper()
	s, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "metadata.db"))
	if err := s.store.SaveWorkflow(&domain.Workflow{ID: "wf", Name: "Monthly close"}); err != nil {
		t.Fatal(err)
	}
	id := uuid.NewString()
	if err := s.store.SaveDataset(&domain.Dataset{ID: id, Name: "Customers"}); err != nil {
		t.Fatal(err)
	}
	return s, id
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
	s, id := startRunServer(t)
	s.snapshotWork.Lock()
	defer s.snapshotWork.Unlock()
	s.datasetRefs.Lock()
	response := make(chan *httptest.ResponseRecorder, 1)
	go func() { response <- startRun(s, id) }()
	select {
	case rec := <-response:
		s.datasetRefs.Unlock()
		t.Fatalf("start answered during a delete: %d %s", rec.Code, rec.Body)
	case <-time.After(100 * time.Millisecond):
	}
	err := s.store.DeleteDataset(id)
	s.datasetRefs.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	assertRunRefused(t, s, <-response, id)
}

// TestStartRunDuringBackupOrCleanup holds the lock a backup or cleanup holds
// and expects the start to answer anyway: accepted, or naming the dataset.
func TestStartRunDuringBackupOrCleanup(t *testing.T) {
	s, id := startRunServer(t)
	s.snapshotWork.Lock()
	start := func(datasetID string) *httptest.ResponseRecorder {
		response := make(chan *httptest.ResponseRecorder, 1)
		go func() { response <- startRun(s, datasetID) }()
		select {
		case rec := <-response:
			return rec
		case <-time.After(10 * time.Second):
			t.Fatal("start blocked behind the backup/cleanup lock")
			return nil
		}
	}
	missing := uuid.NewString()
	assertRunRefused(t, s, start(missing), missing)
	rec := start(id)
	s.snapshotWork.Unlock()
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d, body %s; want 202", rec.Code, rec.Body)
	}
	// Let the queued run finish before the test's directory is removed.
	deadline := time.Now().Add(10 * time.Second)
	for {
		runs, err := s.store.ListAllRuns()
		if err != nil {
			t.Fatal(err)
		}
		if len(runs) == 1 && runs[0].Status != domain.RunStatusRunning {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the accepted run did not finish")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestCleanupKeepsInputsOfStartedRuns covers a start before a cleanup's plan
// (the running run retains its input) and one after it (the claim does).
func TestCleanupKeepsInputsOfStartedRuns(t *testing.T) {
	s, id := startRunServer(t)
	run := &domain.Run{ID: "r", WorkflowID: "wf", Status: domain.RunStatusRunning, InputFiles: map[string]string{"main": id}}
	stop := s.collectStartClaims()
	defer stop()
	if err := s.saveStartedRun(run); err != nil {
		t.Fatal(err)
	}
	if !retainedDatasets(nil, []*domain.Run{run}, 0)[id] {
		t.Error("cleanup plan would delete a running run's input")
	}
	ds, err := s.store.GetDataset(id)
	if err != nil {
		t.Fatal(err)
	}
	if _, deleted, err := s.deleteUnclaimed(ds); err != nil || deleted {
		t.Fatalf("deleted %v, error %v; want the claimed dataset kept", deleted, err)
	}
	if _, err := s.store.GetDataset(id); err != nil {
		t.Fatalf("claimed dataset removed: %v", err)
	}
}

// TestRunInputMetadataNamesMissingDataset covers starts that skip the HTTP
// check, such as an inbox run with a deleted reference dataset.
func TestRunInputMetadataNamesMissingDataset(t *testing.T) {
	s, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "metadata.db"))
	for _, id := range []string{uuid.NewString(), strings.Repeat("a1", 32)} {
		_, err := s.runInputMetadata(context.Background(), id)
		if err == nil || !strings.Contains(err.Error(), "dataset not found") || !strings.Contains(err.Error(), id) {
			t.Errorf("error %v; want dataset %s named as missing", err, id)
		}
	}
}
