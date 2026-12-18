package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"datamancer/src/backend/duckdb"
	"datamancer/src/backend/store"
)

func TestErrorResponses(t *testing.T) {
	s := &Server{}
	cause := errors.New("unknown column \"x\"")
	for _, tc := range []struct {
		name      string
		err       error
		input     bool
		status    int
		message   string // substring of the response body
		forbidden string // must not appear in the body
	}{
		{"workflow problem", workflowProblem{status: http.StatusConflict, message: "stale revision"}, false, http.StatusConflict, "stale revision", ""},
		{"busy", errSnapshotBusy, false, http.StatusConflict, errSnapshotBusy.Error(), ""},
		{"limit", fmt.Errorf("%w: too many columns", errMaterializationLimit), true, http.StatusRequestEntityTooLarge, "too many columns", ""},
		{"page", duckdb.ErrPageTooLarge, true, http.StatusRequestEntityTooLarge, "page", ""},
		{"deadline", context.DeadlineExceeded, true, http.StatusGatewayTimeout, "time budget", ""},
		{"cancelled", context.Canceled, false, http.StatusRequestTimeout, "cancelled", ""},
		{"not found", store.ErrDatasetNotFound, false, http.StatusNotFound, "dataset not found", ""},
		{"findings not found", errFindingsNotFound, true, http.StatusNotFound, "compare step findings not found", ""},
		{"internal", cause, false, http.StatusInternalServerError, "internal server error", "unknown column"},
		{"engine failure in input operation", fmt.Errorf("%w: %v", errDatasetExecution, cause), true, http.StatusInternalServerError, "internal server error", "unknown column"},
		{"input", cause, true, http.StatusBadRequest, "unknown column", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			if tc.input {
				s.writeInputErr(rec, tc.err)
			} else {
				s.writeErr(rec, tc.err)
			}
			body := rec.Body.String()
			if rec.Code != tc.status || !strings.Contains(body, tc.message) || (tc.forbidden != "" && strings.Contains(body, tc.forbidden)) {
				t.Fatalf("status %d body %s; want %d containing %q", rec.Code, body, tc.status, tc.message)
			}
		})
	}
}
