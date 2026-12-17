package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/events"
	"datamancer/src/backend/scheduler"
)

func TestFindingsQueryOwnershipScopesRunAndStepAndReturnsSummary(t *testing.T) {
	st := openTestStore(t)
	s := newTestServer(t, st, events.New(), scheduler.New())
	if err := s.duckDB.ExecSQL(t.Context(), `CREATE TABLE findings_fixture AS SELECT 'value_discrepancy' category, 'different' field_result, '1' id, '[1,"US"]' expected_raw_key, '[" 1 ","us"]' actual_raw_key, 'amount' field, 'decimal:10' expected, 'decimal:11' actual, 'DECIMAL' expected_type, 'DECIMAL' actual_type, CAST(1 AS DECIMAL(38,18)) delta, CAST(0 AS DECIMAL(38,18)) tolerance, NULL reason, 1 row_count, ['expected:0'] expected_row_ids, ['actual:0'] actual_row_ids`); err != nil {
		t.Fatal(err)
	}
	path := st.DatasetSnapshotPath("findings-fixture")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.duckDB.SnapshotParquet(t.Context(), "findings_fixture", path); err != nil {
		t.Fatal(err)
	}
	cols, err := s.duckDB.DescribeTable(t.Context(), "findings_fixture")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.persistDataset(&domain.Dataset{ID: "findings-fixture", Name: "findings", SnapshotPath: path, Columns: cols, RowCount: 1, CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveRun(&domain.Run{ID: "run-findings", WorkflowID: "wf", Status: domain.RunStatusSucceeded, StartedAt: time.Now(), CompareSummaries: map[string]domain.CompareSummary{"compare": {StepID: "compare", FindingsDataset: "findings-fixture", Discrepant: 1}}}); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/runs/run-findings/compare/compare/findings?category=value_discrepancy&limit=1", nil)
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if !contains(rec.Body.String(), `"total":1`) || !contains(rec.Body.String(), `"discrepant":1`) {
		t.Fatalf("response did not contain persisted page and summary: %s", rec.Body.String())
	}

	foreign := httptest.NewRequest(http.MethodGet, "/runs/run-findings/compare/missing/findings", nil)
	foreignRec := httptest.NewRecorder()
	s.mux.ServeHTTP(foreignRec, foreign)
	if foreignRec.Code != http.StatusNotFound {
		t.Fatalf("missing step status = %d", foreignRec.Code)
	}
}

func contains(s, part string) bool { return strings.Contains(s, part) }
