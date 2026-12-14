package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"refinery/src/backend/domain"
)

func TestPageByteBudgetIsCheckedInsideDuckDB(t *testing.T) {
	s, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "metadata.db"))
	query := fmt.Sprintf("SELECT repeat('x', %d) AS value FROM range(2)", maxGoValueBytes/2+1)
	ds, err := s.sqlDataset(t.Context(), &domain.Dataset{ID: "generated", Name: "wide values"}, query, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.getDatasetPage(t.Context(), ds.ID, 0, 2); !errors.Is(err, errMaterializationLimit) {
		t.Fatalf("oversized page not refused: %v", err)
	}
	rows, total, err := s.getDatasetPage(t.Context(), ds.ID, 1, 1)
	if err != nil || len(rows) != 1 || total != 2 {
		t.Fatalf("smaller page failed: rows %d, total %d, error %v", len(rows), total, err)
	}
}

func TestUndoCacheExpiresAndEvictsOldestEntries(t *testing.T) {
	now := time.Now()
	s := &Server{snapshots: map[string]snapshotEntry{}}
	for i := 0; i < maxDatasetCacheSize; i++ {
		s.snapshots[fmt.Sprint("filler", i)] = snapshotEntry{dataset: &domain.Dataset{}, expiresAt: now.Add(time.Duration(i+2) * time.Minute)}
	}
	s.snapshots["old"] = snapshotEntry{dataset: &domain.Dataset{}, expiresAt: now.Add(time.Minute)}
	s.storeSnapshot("input", "step", &domain.Dataset{ID: "input", Rows: []domain.Row{{"x": 1}}})
	if _, exists := s.snapshots["old"]; exists {
		t.Fatal("oldest undo entry was retained over the limit")
	}
	if got, ok := s.getSnapshot("input", "step"); !ok || got.Rows != nil {
		t.Fatalf("undo entry should hold metadata only: %+v, %v", got, ok)
	}
	s.snapshots["expired:step"] = snapshotEntry{dataset: &domain.Dataset{}, expiresAt: now.Add(-time.Minute)}
	if _, ok := s.getSnapshot("expired", "step"); ok {
		t.Fatal("expired undo returned")
	}
	if _, exists := s.snapshots["expired:step"]; exists {
		t.Fatal("expired undo was not released")
	}
	for i := 0; i < maxDatasetCacheSize+2; i++ {
		s.storeSnapshot(fmt.Sprint(i), "step", &domain.Dataset{})
	}
	if len(s.snapshots) > maxDatasetCacheSize {
		t.Fatalf("undo count unbounded: %d", len(s.snapshots))
	}
}

func TestHTTPBudgetBoundsConcurrentAdmissions(t *testing.T) {
	entered, done, release := make(chan struct{}, 2), make(chan struct{}, 2), make(chan struct{})
	handler := withOperationBudget(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { entered <- struct{}{}; <-release }))
	for i := 0; i < 2; i++ {
		go func() {
			handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/health", nil))
			done <- struct{}{}
		}()
	}
	defer func() { close(release); <-done; <-done }()
	for i := 0; i < 2; i++ {
		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			t.Fatal("admission failed")
		}
	}
	request := httptest.NewRequest(http.MethodGet, "/health", nil)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request.WithContext(ctx))
	if recorder.Code != http.StatusGatewayTimeout {
		t.Fatalf("queued request status %d", recorder.Code)
	}
}
