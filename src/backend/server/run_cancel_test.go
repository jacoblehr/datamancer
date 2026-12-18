package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"datamancer/src/backend/domain"
)

func TestCancelReturnsWorkerOutcomeWithoutRewritingIt(t *testing.T) {
	for _, status := range []domain.RunStatus{domain.RunStatusCancelled, domain.RunStatusSucceeded} {
		t.Run(string(status), func(t *testing.T) {
			s, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "metadata.db"))
			var wf domain.Workflow
			lifecycleRequest(t, s, http.MethodPost, "/workflows", map[string]any{"name": "Orders"}, &wf)
			run := &domain.Run{ID: "attempt", WorkflowID: wf.ID, Status: domain.RunStatusRunning, StartedAt: time.Now()}
			if err := s.store.SaveRun(run); err != nil {
				t.Fatal(err)
			}
			job := s.sched.Submit(t.Context(), run.ID, func(ctx context.Context) error {
				<-ctx.Done()
				// Simulate the worker reaching its terminal write with progress the
				// cancellation handler's initial read did not see.
				run.Status = status
				run.StepDatasetIDs = []string{"last-step"}
				return s.store.SaveRun(run)
			})
			defer s.sched.Close()
			rec := httptest.NewRecorder()
			s.mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/runs/attempt/cancel", nil))
			if err := job.Wait(); err != nil {
				t.Fatal(err)
			}
			if status == domain.RunStatusCancelled {
				var response domain.Run
				if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &response) != nil || len(response.StepDatasetIDs) != 1 {
					t.Fatalf("cancel returned stale progress: %d %s", rec.Code, rec.Body)
				}
			} else if rec.Code != http.StatusConflict {
				t.Fatalf("completed run must not report cancellation: %d %s", rec.Code, rec.Body)
			}
			saved, err := s.store.GetRun(run.ID)
			if err != nil || saved.Status != status || len(saved.StepDatasetIDs) != 1 {
				t.Fatalf("worker outcome was overwritten: %+v, %v", saved, err)
			}
		})
	}
}
