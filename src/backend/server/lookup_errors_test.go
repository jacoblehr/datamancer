package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"refinery/src/backend/events"
	"refinery/src/backend/scheduler"
)

// Lookups answer 404 only when the record is missing. A storage failure is a
// 500 that does not leak the underlying error text.
func TestLookupErrorsSeparateMissingFromFailure(t *testing.T) {
	paths := []string{
		"/workflows/missing",
		"/workflows/missing/recipe",
		"/workflows/missing/automation",
		"/workflows/missing/versions",
		"/workflows/missing/versions/1/recipe",
		"/runs/missing",
		"/projects/missing",
		"/profile/missing",
	}
	st := openTestStore(t)
	s := newTestServer(t, st, events.New(), scheduler.New())
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		s.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}
	for _, path := range paths {
		if rec := get(path); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s on a healthy store = %d, want 404 (%s)", path, rec.Code, rec.Body)
		}
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		rec := get(path)
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("GET %s on a closed store = %d, want 500 (%s)", path, rec.Code, rec.Body)
		}
		if strings.Contains(rec.Body.String(), "sql") {
			t.Errorf("GET %s leaked a storage error: %s", path, rec.Body)
		}
	}
}
