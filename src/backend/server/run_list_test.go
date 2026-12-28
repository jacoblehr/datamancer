package server

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"datamancer/src/backend/domain"
)

func TestListRunsPaging(t *testing.T) {
	s, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "metadata.db"))
	start := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	saveWorkflowFixtures(t, s.store, "wf", "other")
	success := domain.RunStatusSucceeded
	for _, run := range []domain.Run{
		{ID: "oldest", WorkflowID: "wf", Status: success, StartedAt: start},
		{ID: "first-tie", WorkflowID: "wf", Status: success, StartedAt: start.Add(time.Second)},
		{ID: "second-tie", WorkflowID: "wf", Status: success, StartedAt: start.Add(time.Second)},
		{ID: "failed", WorkflowID: "wf", Status: domain.RunStatusFailed, StartedAt: start.Add(2 * time.Second)},
		{ID: "other-workflow", WorkflowID: "other", Status: success, StartedAt: start.Add(3 * time.Second)},
	} {
		if err := s.store.SaveRun(&run); err != nil {
			t.Fatal(err)
		}
	}

	const path = "/workflows/wf/runs"
	for _, tc := range []struct {
		query string
		want  []string
	}{
		{"", []string{"failed", "first-tie", "second-tie", "oldest"}},
		{"?limit=2", []string{"failed", "first-tie"}},
		{"?limit=2&offset=2", []string{"second-tie", "oldest"}},
		{"?limit=1&status=succeeded", []string{"first-tie"}},
		{"?limit=2&status=succeeded&offset=1", []string{"second-tie", "oldest"}},
		{"?limit=1&before=failed&status=succeeded", []string{"first-tie"}},
		{"?limit=1&before=oldest", nil},
		{"?limit=1&offset=40", nil},
		{"?limit=1&status=running", nil},
	} {
		t.Run(path+tc.query, func(t *testing.T) {
			var runs []domain.Run
			lifecycleRequest(t, s, http.MethodGet, path+tc.query, nil, &runs)
			if runs == nil {
				t.Fatal("expected a JSON array, not null")
			}
			ids := make([]string, 0, len(runs))
			for _, run := range runs {
				ids = append(ids, run.ID)
			}
			if !slices.Equal(ids, tc.want) {
				t.Fatalf("got run IDs %v, want %v", ids, tc.want)
			}
		})
	}

	for _, query := range []string{
		"?limit=", "?limit=0", "?limit=-1", "?limit=201", "?limit=1.2", "?limit=1&offset=-1", "?offset=1",
		"?status=succeeded", "?limit=1&status=unknown", "?before=oldest", "?limit=1&before=",
		"?limit=1&before=oldest&offset=0", "?limit=1&before=missing", "?limit=1&before=other-workflow",
	} {
		t.Run("invalid"+query, func(t *testing.T) {
			rec := httptest.NewRecorder()
			s.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path+query, nil))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("got HTTP %d, want 400: %s", rec.Code, rec.Body.String())
			}
		})
	}

	t.Run("cursor stays put when a newer run is inserted", func(t *testing.T) {
		var first []domain.Run
		lifecycleRequest(t, s, http.MethodGet, path+"?limit=2", nil, &first)
		if len(first) != 2 || first[1].ID != "first-tie" {
			t.Fatalf("unexpected first page: %+v", first)
		}
		if err := s.store.SaveRun(&domain.Run{ID: "new", WorkflowID: "wf", Status: success, StartedAt: start.Add(4 * time.Second)}); err != nil {
			t.Fatal(err)
		}
		var next []domain.Run
		lifecycleRequest(t, s, http.MethodGet, path+"?limit=2&before="+first[1].ID, nil, &next)
		if len(next) != 2 || next[0].ID != "second-tie" || next[1].ID != "oldest" {
			t.Fatalf("cursor moved or skipped a tied timestamp: %+v", next)
		}
	})
}
