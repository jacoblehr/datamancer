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

func TestFindingsExportPublicSeamIsCompleteAndDeterministic(t *testing.T) {
	st := openTestStore(t)
	s := newTestServer(t, st, events.New(), scheduler.New())
	if err := s.duckDB.ExecSQL(t.Context(), `CREATE TABLE export_fixture AS
		SELECT 'value_discrepancy' category, 'different' field_result, 'a' id,
			'["a",null]' expected_raw_key, '["A",null]' actual_raw_key, 'amount' field,
			'10.10' expected, '10.11' actual, 'DECIMAL' expected_type, 'DECIMAL' actual_type,
			CAST(0.01 AS DECIMAL(38,18)) delta, CAST(0.00 AS DECIMAL(38,18)) tolerance,
			'<unsafe>' reason, 1 row_count, ['expected:2','expected:1'] expected_row_ids, ['actual:3'] actual_row_ids
		UNION ALL SELECT 'missing', NULL, 'b', '["b"]', NULL, NULL, NULL, NULL, NULL, NULL,
			NULL, NULL, NULL, 1, ['expected:4'], NULL`); err != nil {
		t.Fatal(err)
	}
	path := st.DatasetSnapshotPath("export-fixture")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.duckDB.SnapshotParquet(t.Context(), "export_fixture", path); err != nil {
		t.Fatal(err)
	}
	cols, err := s.duckDB.DescribeTable(t.Context(), "export_fixture")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.persistDataset(&domain.Dataset{ID: "export-fixture", Name: "findings", SnapshotPath: path, Columns: cols, RowCount: 2, CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveRun(&domain.Run{ID: "run-export", WorkflowID: "wf", Status: domain.RunStatusSucceeded, StartedAt: time.Now(), CompareSummaries: map[string]domain.CompareSummary{"compare": {StepID: "compare", FindingsDataset: "export-fixture", Discrepant: 1, Missing: 1}}}); err != nil {
		t.Fatal(err)
	}

	get := func(suffix string) string {
		req := httptest.NewRequest(http.MethodGet, "/runs/run-export/compare/compare/findings"+suffix, nil)
		rec := httptest.NewRecorder()
		s.mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, body = %s", suffix, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	csv1, csv2 := get(".csv"), get(".csv")
	if csv1 != csv2 {
		t.Fatal("repeated CSV exports differ")
	}
	if !strings.HasPrefix(csv1, "category,field_result,key,expected_raw_key,actual_raw_key,") || !strings.Contains(csv1, "<unsafe>") {
		t.Fatalf("unexpected CSV export: %s", csv1)
	}
	if strings.Contains(csv1, "run-export") {
		t.Fatal("CSV leaked volatile run metadata")
	}
	json1, json2 := get(".json"), get(".json")
	if json1 != json2 {
		t.Fatal("repeated JSON exports differ")
	}
	if lines := strings.Count(strings.TrimSpace(json1), "\n") + 1; lines != 2 {
		t.Fatalf("JSONL lines = %d, body = %s", lines, json1)
	}
	if !strings.Contains(json1, `"expected_row_ids":["expected:1","expected:2"]`) {
		t.Fatalf("source IDs were not canonicalized: %s", json1)
	}
	if strings.Contains(json1, "run-export") {
		t.Fatal("JSON leaked volatile run metadata")
	}
}
