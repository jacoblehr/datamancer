package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/duckdb"
	"datamancer/src/backend/events"
	"datamancer/src/backend/scheduler"
)

func TestSourceRowsReturnsBothProvenanceSidesWithoutOrdinal(t *testing.T) {
	st := openTestStore(t)
	s := newTestServer(t, st, events.New(), scheduler.New())
	expected := persistSourceRowsDataset(t, s, st, "expected_source", `SELECT 0::BIGINT AS "__datamancer_source_ordinal", 'legacy' AS name, 10 AS amount`)
	actual := persistSourceRowsDataset(t, s, st, "actual_source", `SELECT 1::BIGINT AS "__datamancer_source_ordinal", 'replacement' AS name, 11 AS amount`)
	if err := st.SaveRun(&domain.Run{
		ID: "run-source-rows", WorkflowID: "wf", Status: domain.RunStatusSucceeded, StartedAt: time.Now(),
		InputDatasetID: expected.ID, Binding: &domain.InputBinding{DatasetID: expected.ID},
		ReferenceInputs:  map[string]*domain.RunReferenceInput{"reference": {DatasetID: actual.ID, Binding: domain.InputBinding{DatasetID: actual.ID}}},
		Provenance:       &domain.RunProvenance{Snapshots: map[string]string{"main": expected.ID, "reference": actual.ID}},
		CompareSummaries: map[string]domain.CompareSummary{"compare": {StepID: "compare", FindingsDataset: "private-findings"}},
	}); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/runs/run-source-rows/compare/compare/source-rows?ids=expected:0,actual:1", nil)
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !contains(body, `"expected:0"`) || !contains(body, `"actual:1"`) || !contains(body, `"legacy"`) || !contains(body, `"replacement"`) {
		t.Fatalf("source rows missing from response: %s", body)
	}
	if contains(body, duckdb.SourceOrdinalColumn) {
		t.Fatalf("reserved ordinal leaked: %s", body)
	}
}

func TestSourceRowsRejectsMalformedIDsAndCapsDuplicateGroups(t *testing.T) {
	st := openTestStore(t)
	s := newTestServer(t, st, events.New(), scheduler.New())
	expected := persistSourceRowsDataset(t, s, st, "expected_many", `SELECT i::BIGINT AS "__datamancer_source_ordinal", 'duplicate' AS key FROM range(60) r(i)`)
	actual := persistSourceRowsDataset(t, s, st, "actual_many", `SELECT 0::BIGINT AS "__datamancer_source_ordinal", 'actual' AS key`)
	if err := st.SaveRun(&domain.Run{ID: "run-source-bounds", WorkflowID: "wf", Status: domain.RunStatusSucceeded, StartedAt: time.Now(), InputDatasetID: expected.ID, Binding: &domain.InputBinding{DatasetID: expected.ID}, ReferenceInputs: map[string]*domain.RunReferenceInput{"reference": {DatasetID: actual.ID, Binding: domain.InputBinding{DatasetID: actual.ID}}}, Provenance: &domain.RunProvenance{Snapshots: map[string]string{"main": expected.ID, "reference": actual.ID}}, CompareSummaries: map[string]domain.CompareSummary{"compare": {StepID: "compare"}}}); err != nil {
		t.Fatal(err)
	}
	bad := httptest.NewRecorder()
	s.mux.ServeHTTP(bad, httptest.NewRequest(http.MethodGet, "/runs/run-source-bounds/compare/compare/source-rows?ids=expected:-1", nil))
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("malformed status = %d", bad.Code)
	}
	ids := make([]string, 60)
	for i := range ids {
		ids[i] = "expected:" + strconv.Itoa(i)
	}
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/runs/run-source-bounds/compare/compare/source-rows?ids="+strings.Join(ids, ","), nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("duplicate status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if !contains(rec.Body.String(), `"expected":60`) || !contains(rec.Body.String(), `"omitted"`) {
		t.Fatalf("duplicate cap missing: %s", rec.Body.String())
	}
}

func persistSourceRowsDataset(t *testing.T, s *Server, st interface{ DatasetSnapshotPath(string) string }, id, query string) *domain.Dataset {
	t.Helper()
	if err := s.duckDB.ExecSQL(t.Context(), "CREATE TABLE "+id+" AS "+query); err != nil {
		t.Fatal(err)
	}
	path := st.DatasetSnapshotPath(id)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.duckDB.SnapshotParquet(t.Context(), id, path); err != nil {
		t.Fatal(err)
	}
	cols, err := s.duckDB.DescribeTable(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	ds := &domain.Dataset{ID: id, Name: id, SnapshotPath: path, Columns: cols, RowCount: 1, CreatedAt: time.Now()}
	if err := s.persistDataset(ds); err != nil {
		t.Fatal(err)
	}
	return ds
}
