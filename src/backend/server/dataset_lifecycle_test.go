package server

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/events"
	"datamancer/src/backend/store"
)

// privateDB is a database path in a data folder of its own under dir, so that a
// test can export into dir itself.
func privateDB(t *testing.T, dir, name string) string {
	t.Helper()
	data := filepath.Join(dir, "data")
	if err := os.MkdirAll(data, 0o700); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(data, name)
}

func lifecycleServer(t *testing.T, dbPath string) (*Server, func()) {
	t.Helper()
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(st, events.New())
	if err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	closeServer := func() {
		once.Do(func() {
			s.Close()
			st.Close()
		})
	}
	t.Cleanup(closeServer)
	return s, closeServer
}

// commitTransform applies one transform to a dataset and publishes the result,
// as a workflow step does, and decodes its summary into result.
func commitTransform(t *testing.T, s *Server, body, result any) {
	t.Helper()
	var req struct {
		DatasetID string               `json:"datasetId"`
		Spec      domain.TransformSpec `json:"spec"`
	}
	data, err := json.Marshal(body)
	if err == nil {
		err = json.Unmarshal(data, &req)
	}
	if err != nil {
		t.Fatal(err)
	}
	ds, err := s.dataset(req.DatasetID)
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.applyDatasetTransform(t.Context(), ds, req.Spec, ds.ProjectID, "")
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	if result != nil {
		data, _ := json.Marshal(out)
		if err := json.Unmarshal(data, result); err != nil {
			t.Fatal(err)
		}
	}
}

func lifecycleRequest(t *testing.T, s *Server, method, path string, body, result any) {
	t.Helper()
	var data []byte
	if body != nil {
		var err error
		data, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, req)
	if rec.Code < 200 || rec.Code >= 300 {
		t.Fatalf("%s %s: status %d: %s", method, path, rec.Code, rec.Body.String())
	}
	if result != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), result); err != nil {
			t.Fatalf("%s %s: decode: %v", method, path, err)
		}
	}
}

func importLifecycleCSV(t *testing.T, s *Server, dir string) domain.Dataset {
	t.Helper()
	path := filepath.Join(dir, "customers.csv")
	if err := os.WriteFile(path, []byte("name,email\n Alice ,alice@example.com\n Bob ,bad-email\n Carol ,carol@example.com\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var ds domain.Dataset
	lifecycleRequest(t, s, http.MethodPost, "/import", map[string]any{"filePath": path, "projectId": "project-1"}, &ds)
	if ds.RowCount != 3 {
		t.Fatalf("import: row count %d", ds.RowCount)
	}
	return ds
}

func lifecycleRows(t *testing.T, s *Server, id string) rowsResponse {
	t.Helper()
	var res rowsResponse
	lifecycleRequest(t, s, http.MethodGet, "/datasets/"+id+"/rows", nil, &res)
	return res
}

func TestCSVImportProfilePreviewCommitExport(t *testing.T) {
	dir := t.TempDir()
	s, closeServer := lifecycleServer(t, privateDB(t, dir, "datamancer.db"))
	defer closeServer()
	ds := importLifecycleCSV(t, s, dir)
	if got := lifecycleRows(t, s, ds.ID); got.Total != 3 || len(got.Rows) != 3 {
		t.Fatalf("grid: %+v", got)
	}

	var profile domain.Profile
	lifecycleRequest(t, s, http.MethodPost, "/profile/"+ds.ID, map[string]any{}, &profile)
	found := false
	for _, issue := range profile.Issues {
		if issue.Type == domain.IssueTypeInvalidEmail {
			found = true
		}
	}
	if !found {
		t.Errorf("profile missed invalid email: %+v", profile)
	}

	body := map[string]any{"datasetId": ds.ID, "stepId": "trim-name", "previewRows": 2,
		"spec": map[string]any{"column": "name", "op": "trim"}}
	var preview struct {
		After domain.RowSet `json:"after"`
	}
	lifecycleRequest(t, s, http.MethodPost, "/transform/preview", body, &preview)
	if preview.After.RowCount != 2 || len(preview.After.Rows) != 2 || preview.After.Rows[0]["name"] != "Alice" {
		t.Fatalf("preview: %+v", preview.After)
	}
	var committed domain.Dataset
	commitTransform(t, s, body, &committed)
	if committed.RowCount != 3 {
		t.Fatalf("commit: %+v", committed)
	}
	if committed.ProjectID != ds.ProjectID || committed.SourceID != ds.ID {
		t.Errorf("commit lost project or lineage: %+v", committed)
	}
	if got := lifecycleRows(t, s, committed.ID); len(got.Rows) != 3 || got.Rows[0]["name"] != "Alice" {
		t.Fatalf("committed rows: %+v", got)
	}
	if got := lifecycleRows(t, s, ds.ID).Rows[0]["name"]; got != " Alice " {
		t.Errorf("commit mutated original name: %q", got)
	}

	for _, output := range []struct{ id, name, first string }{
		{ds.ID, "original.csv", " Alice "},
		{committed.ID, "cleaned.csv", "Alice"},
	} {
		path := filepath.Join(dir, output.name)
		lifecycleRequest(t, s, http.MethodPost, "/export", map[string]any{"datasetId": output.id, "outputPath": path}, nil)
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		records, err := csv.NewReader(f).ReadAll()
		f.Close()
		if err != nil || len(records) != 4 || records[1][0] != output.first {
			t.Fatalf("export %s: %v, %v", output.name, records, err)
		}
	}
}

func TestDatasetsSurviveRestartWithoutOriginalFile(t *testing.T) {
	dir := t.TempDir()
	dbPath := privateDB(t, dir, "datamancer.db")
	s, closeServer := lifecycleServer(t, dbPath)
	ds := importLifecycleCSV(t, s, dir)
	var committed domain.Dataset
	commitTransform(t, s, map[string]any{
		"datasetId": ds.ID, "stepId": "trim-name", "spec": map[string]any{"column": "name", "op": "trim"},
	}, &committed)
	closeServer()
	if err := os.Remove(ds.Source.FilePath); err != nil {
		t.Fatal(err)
	}

	s, closeServer = lifecycleServer(t, dbPath)
	defer closeServer()
	// Export/profile must restore independently, without first opening the grid.
	path := filepath.Join(dir, "restored.csv")
	lifecycleRequest(t, s, http.MethodPost, "/export", map[string]any{"datasetId": committed.ID, "outputPath": path}, nil)
	var profile domain.Profile
	lifecycleRequest(t, s, http.MethodPost, "/profile/"+ds.ID, map[string]any{}, &profile)
	for _, want := range []struct{ id, first string }{{ds.ID, " Alice "}, {committed.ID, "Alice"}} {
		got := lifecycleRows(t, s, want.id)
		if got.Total != 3 || len(got.Rows) != 3 || got.Rows[0]["name"] != want.first {
			t.Fatalf("restored %s: %+v", want.id, got)
		}
	}
}

func TestRunOutputSurvivesCacheEvictionAndRestart(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "datamancer.db")
	s, closeServer := lifecycleServer(t, dbPath)
	ds := importLifecycleCSV(t, s, dir)
	wf := &domain.Workflow{ID: "wf-1", ProjectID: "project-1", Name: "Clean customers", Steps: []domain.WorkflowStep{{
		ID: "trim-name", Name: "Trim names", Enabled: true, Type: domain.StepTypeTransform,
		Config: map[string]any{"column": "name", "op": "trim"},
	}}}
	if err := s.store.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	run := &domain.Run{ID: "run-1", WorkflowID: wf.ID, StartedAt: time.Now(), InputFiles: map[string]string{"input": ds.ID}}
	if err := s.executeRun(context.Background(), run, wf); err != nil {
		t.Fatal(err)
	}
	if run.OutputDatasetID == "" {
		t.Fatalf("no output: %+v", run)
	}
	outputID := run.OutputDatasetID
	if got := lifecycleRows(t, s, outputID); len(got.Rows) != 3 || got.Rows[0]["name"] != "Alice" {
		t.Fatalf("output: %+v", got)
	}
	closeServer()
	s, closeServer = lifecycleServer(t, dbPath)
	defer closeServer()
	got := lifecycleRows(t, s, outputID)
	if got.Total != 3 || len(got.Rows) != 3 || got.Rows[0]["name"] != "Alice" {
		t.Fatalf("restarted output: %+v", got)
	}
	storedRun, err := s.store.GetRun(run.ID)
	if err != nil || storedRun.Status != domain.RunStatusSucceeded {
		t.Fatalf("stored run: %+v, %v", storedRun, err)
	}
}

// Imports and restores read datasets from their Parquet snapshots; the DuckDB
// views used along the way must not accumulate in the shared engine.
func TestImportAndRestoreLeaveNoEngineViews(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "datamancer.db")
	s, closeServer := lifecycleServer(t, dbPath)
	ds := importLifecycleCSV(t, s, dir)
	assertNoUserViews(t, s)
	closeServer()

	s, closeServer = lifecycleServer(t, dbPath)
	defer closeServer()
	if got := lifecycleRows(t, s, ds.ID); got.Total != 3 {
		t.Fatalf("restored rows: %+v", got)
	}
	assertNoUserViews(t, s)

	// A damaged snapshot is an error, never an empty dataset.
	if err := os.WriteFile(ds.SnapshotPath, []byte("not parquet"), 0o600); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/datasets/"+ds.ID+"/rows", nil))
	if rec.Code < 400 {
		t.Fatalf("read of a corrupt snapshot: status %d: %s", rec.Code, rec.Body.String())
	}
	assertNoUserViews(t, s)
}

func assertNoUserViews(t *testing.T, s *Server) {
	t.Helper()
	var n int
	if err := s.duckDB.DB().QueryRow(`SELECT count(*) FROM duckdb_views() WHERE NOT internal`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("%d DuckDB view(s) left behind", n)
	}
}
