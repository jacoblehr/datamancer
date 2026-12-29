package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"datamancer/src/backend/domain"
)

// Opening one export must keep identifiers as text and create no workflow or
// recipe file, both for the teaching sample and for an ordinary file.
func TestCustomerSampleOpensWithoutWorkflow(t *testing.T) {
	s, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "metadata.db"))
	var installed SampleProject
	lifecycleRequest(t, s, http.MethodPost, "/samples/customers", nil, &installed)
	if installed.Workflows == nil || len(installed.Workflows) != 0 || len(installed.Datasets) != 1 {
		t.Fatalf("installed: %+v", installed)
	}
	recipes, err := os.ReadDir(filepath.Join(installed.Project.Directory, "workflows"))
	if err != nil || len(recipes) != 0 {
		t.Fatalf("recipe files: %v %v", recipes, err)
	}
	var page struct {
		Rows []map[string]any `json:"rows"`
	}
	lifecycleRequest(t, s, http.MethodGet, "/datasets/"+installed.Datasets[0].ID+"/rows?offset=0&limit=20", nil, &page)
	seen := map[any]int{}
	for _, row := range page.Rows {
		seen[row["customer_id"]]++
	}
	for _, id := range []string{"00123", "123", " 00124 ", "00125 ", " 00127"} {
		if seen[id] != 1 {
			t.Errorf("customer_id %q appears %d times in %v", id, seen[id], seen)
		}
	}
	if seen["00126"] != 2 {
		t.Errorf("duplicate id: %v", seen)
	}
}

// An empty file is refused before a project exists; discarding a failed open
// removes only folders that hold nothing.
func TestOpenFileRefusalsLeaveNothing(t *testing.T) {
	s, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "metadata.db"))
	empty := filepath.Join(t.TempDir(), "empty.csv")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	rec := serve(s, http.MethodPost, "/import/validate-file", `{"filePath":"`+filepath.ToSlash(empty)+`"}`)
	if rec.Code != http.StatusUnprocessableEntity || !contains(rec.Body.String(), "This file has no rows.") {
		t.Fatalf("empty: %d %s", rec.Code, rec.Body)
	}

	var clean, kept domain.Project
	lifecycleRequest(t, s, http.MethodPost, "/projects", map[string]any{"name": "discard-clean"}, &clean)
	lifecycleRequest(t, s, http.MethodPost, "/projects", map[string]any{"name": "discard-kept"}, &kept)
	file := filepath.Join(kept.DatasetsDir(), "mine.csv")
	if err := os.WriteFile(file, []byte("a\n1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{clean.ID, kept.ID} {
		if rec := serve(s, http.MethodDelete, "/projects/"+id+"?discard=true", ""); rec.Code != http.StatusNoContent {
			t.Fatalf("discard: %d %s", rec.Code, rec.Body)
		}
	}
	if _, err := os.Stat(clean.Directory); !os.IsNotExist(err) {
		t.Errorf("empty project folder remains: %v", err)
	}
	if _, err := os.Stat(file); err != nil {
		t.Errorf("discard removed a file: %v", err)
	}
}

// Discard never deletes a project that holds a dataset, a workflow or a run,
// and refuses while an import or run is writing.
func TestDiscardRefusesProjectWithData(t *testing.T) {
	s, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "metadata.db"))
	refused := func(id, why string) {
		t.Helper()
		rec := serve(s, http.MethodDelete, "/projects/"+id+"?discard=true", "")
		if rec.Code != http.StatusConflict {
			t.Fatalf("%s: %d %s", why, rec.Code, rec.Body)
		}
		if _, err := s.store.GetProject(id); err != nil {
			t.Fatalf("%s: project gone: %v", why, err)
		}
	}

	var installed SampleProject
	lifecycleRequest(t, s, http.MethodPost, "/samples/customers", nil, &installed)
	refused(installed.Project.ID, "dataset")
	if _, err := s.store.GetDataset(installed.Datasets[0].ID); err != nil {
		t.Fatalf("dataset gone: %v", err)
	}

	var withWorkflow domain.Project
	lifecycleRequest(t, s, http.MethodPost, "/projects", map[string]any{"name": "discard-workflow"}, &withWorkflow)
	wf := &domain.Workflow{Name: "kept", ProjectID: withWorkflow.ID, Version: 1}
	if err := s.store.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	refused(withWorkflow.ID, "workflow")
	if err := s.store.SaveRun(&domain.Run{WorkflowID: wf.ID, Status: domain.RunStatusSucceeded}); err != nil {
		t.Fatal(err)
	}
	refused(withWorkflow.ID, "run")
	if _, err := s.store.GetWorkflow(wf.ID); err != nil {
		t.Fatalf("workflow gone: %v", err)
	}

	var busy domain.Project
	lifecycleRequest(t, s, http.MethodPost, "/projects", map[string]any{"name": "discard-busy"}, &busy)
	s.snapshotWork.RLock()
	refused(busy.ID, "import in progress")
	s.snapshotWork.RUnlock()
}

// A header-only file imports: it has columns and no rows.
func TestOpenHeaderOnlyFile(t *testing.T) {
	s, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "metadata.db"))
	for name, body := range map[string]string{"header.csv": "id,name\n", "header.tsv": "id\tname\n"} {
		path := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		var ds domain.Dataset
		lifecycleRequest(t, s, http.MethodPost, "/import", map[string]any{"filePath": path}, &ds)
		if ds.RowCount != 0 || len(ds.Columns) != 2 {
			t.Errorf("%s: %d rows, columns %+v", name, ds.RowCount, ds.Columns)
		}
		// The grid needs lists, not null, to say the file has no rows.
		page := serve(s, http.MethodPost, "/datasets/"+ds.ID+"/query", `{"limit":10}`)
		plain := serve(s, http.MethodGet, "/datasets/"+ds.ID+"/rows?offset=0&limit=10", "")
		for _, rec := range []*httptest.ResponseRecorder{page, plain} {
			if rec.Code != http.StatusOK || !contains(rec.Body.String(), `"rows":[]`) || contains(rec.Body.String(), "null") {
				t.Errorf("%s page: %d %s", name, rec.Code, rec.Body)
			}
		}
	}
}

func serve(s *Server, method, path, body string) *httptest.ResponseRecorder {
	rec := newRecorder()
	s.mux.ServeHTTP(rec, httptestRequest(method, path, body))
	return rec
}
