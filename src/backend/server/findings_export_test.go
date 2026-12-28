package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/events"
)

func TestPublishReportReplacesOnlyTheChosenEntry(t *testing.T) {
	dir := t.TempDir()
	original := filepath.Join(dir, "original.txt")
	chosen := filepath.Join(dir, "report.html")
	if err := os.WriteFile(original, []byte("keep this"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(original, chosen); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	if err := publishReport(chosen, []byte("report contents")); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(original); err != nil || string(got) != "keep this" {
		t.Fatalf("original = %q: %v", got, err)
	}
	if got, err := os.ReadFile(chosen); err != nil || string(got) != "report contents" {
		t.Fatalf("report = %q: %v", got, err)
	}
}

func TestCompareReportUsesAuthoritativeDuplicateGroupTotals(t *testing.T) {
	st := openTestStore(t)
	s := newTestServer(t, st, events.New())
	saveWorkflowFixtures(t, st, "wf")
	if err := s.duckDB.ExecSQL(t.Context(), `CREATE TABLE duplicate_fixture AS
		SELECT 'duplicate_key' category, NULL field_result, 'a' id, '["a"]' expected_raw_key, '["a"]' actual_raw_key,
			NULL field, NULL expected, NULL actual, NULL expected_type, NULL actual_type, NULL delta, NULL tolerance,
			NULL reason, 2 row_count, ['expected:1','expected:2'] expected_row_ids, ['actual:1','actual:2'] actual_row_ids
		UNION ALL SELECT 'duplicate_key', NULL, 'b', '["b"]', '["b"]', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL,
			2, ['expected:3','expected:4'], ['actual:3','actual:4']`); err != nil {
		t.Fatal(err)
	}
	path := st.DatasetSnapshotPath("duplicate-fixture")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.duckDB.SnapshotParquet(t.Context(), "duplicate_fixture", path); err != nil {
		t.Fatal(err)
	}
	cols, err := s.duckDB.DescribeTable(t.Context(), "duplicate_fixture")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.persistDataset(&domain.Dataset{ID: "duplicate-fixture", Name: "findings", SnapshotPath: path, Columns: cols, RowCount: 2, CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveRun(&domain.Run{ID: "run-duplicates", WorkflowID: "wf", Status: domain.RunStatusSucceeded, StartedAt: time.Now(), CompareSummaries: map[string]domain.CompareSummary{"compare": {StepID: "compare", FindingsDataset: "duplicate-fixture", ExpectedDupes: 4, ActualDupes: 4}}}); err != nil {
		t.Fatal(err)
	}
	html, err := s.RunReport(&domain.Run{ID: "run-duplicates", WorkflowID: "wf", Status: domain.RunStatusSucceeded, StartedAt: time.Now(), CompareSummaries: map[string]domain.CompareSummary{"compare": {StepID: "compare", FindingsDataset: "duplicate-fixture", ExpectedDupes: 4, ActualDupes: 4}}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(html), "duplicate_key <span class=\"meta\">(2 total; shown 2, omitted 0)") {
		t.Fatalf("report used summary duplicate rows instead of finding groups: %s", html)
	}
}

func TestFindingsExportHandlesZeroRowsAndDateValues(t *testing.T) {
	st := openTestStore(t)
	s := newTestServer(t, st, events.New())
	saveWorkflowFixtures(t, st, "wf")
	if err := s.duckDB.ExecSQL(t.Context(), `CREATE TABLE date_findings AS
		SELECT 'value_discrepancy' category, 'different' field_result, 'date-row' id,
			'["date-row"]' expected_raw_key, '["date-row"]' actual_raw_key, 'as_of' field,
			DATE '2025-01-02' expected, DATE '2025-01-03' actual, 'DATE' expected_type, 'DATE' actual_type,
			CAST(NULL AS DECIMAL(38,18)) delta, CAST(NULL AS DECIMAL(38,18)) tolerance,
			NULL reason, 1 row_count, ['expected:1'] expected_row_ids, ['actual:1'] actual_row_ids`); err != nil {
		t.Fatal(err)
	}
	if err := s.duckDB.ExecSQL(t.Context(), `CREATE TABLE empty_findings AS
		SELECT CAST('value_discrepancy' AS VARCHAR) category, CAST('different' AS VARCHAR) field_result,
			CAST('' AS VARCHAR) id, CAST('[]' AS VARCHAR) expected_raw_key, CAST('[]' AS VARCHAR) actual_raw_key,
			CAST('as_of' AS VARCHAR) field, CAST(NULL AS DATE) expected, CAST(NULL AS DATE) actual,
			CAST('DATE' AS VARCHAR) expected_type, CAST('DATE' AS VARCHAR) actual_type,
			CAST(NULL AS DECIMAL(38,18)) delta, CAST(NULL AS DECIMAL(38,18)) tolerance,
			CAST(NULL AS VARCHAR) reason, CAST(0 AS BIGINT) row_count,
			CAST([] AS VARCHAR[]) expected_row_ids, CAST([] AS VARCHAR[]) actual_row_ids WHERE false`); err != nil {
		t.Fatal(err)
	}
	persist := func(table, dataset, run string) {
		t.Helper()
		path := st.DatasetSnapshotPath(dataset)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := s.duckDB.SnapshotParquet(t.Context(), table, path); err != nil {
			t.Fatal(err)
		}
		cols, err := s.duckDB.DescribeTable(t.Context(), table)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.persistDataset(&domain.Dataset{ID: dataset, Name: "findings", SnapshotPath: path, Columns: cols, CreatedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
		if err := st.SaveRun(&domain.Run{ID: run, WorkflowID: "wf", Status: domain.RunStatusSucceeded, StartedAt: time.Now(), CompareSummaries: map[string]domain.CompareSummary{"compare": {StepID: "compare", FindingsDataset: dataset}}}); err != nil {
			t.Fatal(err)
		}
	}
	persist("date_findings", "date-findings", "run-date-findings")
	persist("empty_findings", "empty-findings", "run-empty-findings")
	get := func(run, suffix string) string { return exportFindingsFile(t, s, run, suffix) }
	dateCSV := get("run-date-findings", ".csv")
	if !strings.Contains(dateCSV, "2025-01-02") || !strings.Contains(dateCSV, "2025-01-03") {
		t.Fatalf("date values were not serialized through findings export: %s", dateCSV)
	}
	for _, suffix := range []string{".csv", ".json"} {
		body := get("run-empty-findings", suffix)
		if suffix == ".csv" && !strings.HasPrefix(body, "category,field_result,key,") {
			t.Fatalf("empty CSV omitted canonical header: %s", body)
		}
		if suffix == ".json" && strings.TrimSpace(body) != "" {
			t.Fatalf("empty JSONL emitted findings rows: %s", body)
		}
	}
}

func TestFindingsExportPublicSeamIsCompleteAndDeterministic(t *testing.T) {
	st := openTestStore(t)
	s := newTestServer(t, st, events.New())
	saveWorkflowFixtures(t, st, "wf")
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

	get := func(suffix string) string { return exportFindingsFile(t, s, "run-export", suffix) }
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
	for _, out := range []string{filepath.Join(t.TempDir(), "findings.xlsx"), filepath.Join(filepath.Dir(path), "findings.csv")} {
		data, _ := json.Marshal(map[string]string{"outputPath": out})
		rec := httptest.NewRecorder()
		s.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/runs/run-export/compare/compare/export", bytes.NewReader(data)))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400: %s", out, rec.Code, rec.Body.String())
		}
	}
}

// exportFindingsFile exports a run's compare findings to a file with the
// given extension and returns its contents.
func exportFindingsFile(t *testing.T, s *Server, runID, ext string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "findings"+ext)
	lifecycleRequest(t, s, http.MethodPost, "/runs/"+runID+"/compare/compare/export", map[string]string{"outputPath": out}, nil)
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestFindingsExportRequiresAPathAndFindings(t *testing.T) {
	st := openTestStore(t)
	s := newTestServer(t, st, events.New())
	saveWorkflowFixtures(t, st, "wf")
	if err := st.SaveRun(&domain.Run{ID: "run-missing", WorkflowID: "wf", Status: domain.RunStatusSucceeded, StartedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		body map[string]string
		want int
	}{
		{map[string]string{}, http.StatusBadRequest},
		{map[string]string{"outputPath": filepath.Join(t.TempDir(), "f.csv")}, http.StatusNotFound},
	} {
		data, _ := json.Marshal(tc.body)
		rec := httptest.NewRecorder()
		s.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/runs/run-missing/compare/compare/export", bytes.NewReader(data)))
		if rec.Code != tc.want {
			t.Errorf("%v: status %d, want %d: %s", tc.body, rec.Code, tc.want, rec.Body.String())
		}
	}
}
