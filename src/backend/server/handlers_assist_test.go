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

	"datamancer/src/backend/catalog"
	"datamancer/src/backend/diagnose"
	"datamancer/src/backend/domain"
	"datamancer/src/backend/generate"
)

func TestGenerateRecipeEndpointDraftsFromScanWithoutCellValues(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	file := filepath.Join(dir, "people.csv")
	if err := os.WriteFile(file, []byte("name,email\n Ada ,ada@example.com\nBob,bob@example.com\n Cy ,cy@example.com\n Ada ,ada@example.com\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var ds struct {
		ID string `json:"id"`
	}
	lifecycleRequest(t, s, http.MethodPost, "/import", map[string]any{"source": map[string]any{"type": "file", "filePath": file}}, &ds)

	var draft generate.Draft
	lifecycleRequest(t, s, http.MethodPost, "/datasets/"+ds.ID+"/generate-recipe", nil, &draft)
	if !draft.Validation.Valid || !strings.Contains(draft.Recipe, "op: trim") || !strings.Contains(draft.Recipe, "op: dedup_rows") {
		t.Fatalf("draft: %+v\n%s", draft.Validation, draft.Recipe)
	}
	// The scan, reasons and recipe describe the data without quoting it.
	for _, secret := range []string{"ada@example.com", "bob@example.com"} {
		if strings.Contains(draft.Recipe, secret) {
			t.Errorf("draft recipe contains cell value %q", secret)
		}
	}
	if all, err := s.store.ListAllDatasets(); err != nil || len(all) != 1 {
		t.Fatalf("generate-recipe created datasets: %+v %v", all, err)
	}
}

func TestValidateRecipeAndCatalogEndpoints(t *testing.T) {
	s, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "metadata.db"))
	var report catalog.Report
	lifecycleRequest(t, s, http.MethodPost, "/recipes/validate",
		map[string]string{"recipe": "version: workflow.v1\nname: x\nsteps:\n  - {id: a, type: transform, op: trimm, column: c}\n"}, &report)
	if report.Valid || len(report.Errors) != 1 || report.Errors[0].Step != 1 {
		t.Fatalf("report: %+v", report)
	}
	var cat struct {
		Steps       []catalog.Step           `json:"steps"`
		Expressions catalog.SQLExpressionDoc `json:"expressions"`
	}
	lifecycleRequest(t, s, http.MethodGet, "/catalog", nil, &cat)
	if len(cat.Steps) != len(catalog.Steps()) || len(cat.Expressions.Functions) == 0 || len(cat.Expressions.Notes) == 0 {
		t.Fatalf("catalog: %d steps", len(cat.Steps))
	}
}

func TestRunFixEndpointDiagnosesAFailedRunOnly(t *testing.T) {
	s, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "metadata.db"))
	saveWorkflowFixtures(t, s.store, "wf")
	failed := &domain.Run{ID: "failed-run", WorkflowID: "wf", Status: domain.RunStatusFailed, StartedAt: time.Now(),
		CheckFailure: &domain.RunCheckFailure{StepID: "check", StepName: "Unique id", Check: "unique", Columns: []string{"id"}, Summary: "check failed: 3 duplicate value(s) of id (expected 0)"}}
	ok := &domain.Run{ID: "ok-run", WorkflowID: "wf", Status: domain.RunStatusSucceeded, StartedAt: time.Now()}
	for _, run := range []*domain.Run{failed, ok} {
		if err := s.store.SaveRun(run); err != nil {
			t.Fatal(err)
		}
	}
	var diagnosis diagnose.Diagnosis
	lifecycleRequest(t, s, http.MethodGet, "/runs/failed-run/fix", nil, &diagnosis)
	if !strings.Contains(diagnosis.Summary, "uniqueness check") || len(diagnosis.Suggestions) == 0 || diagnosis.Suggestions[0].Title == "" {
		t.Fatalf("diagnosis: %+v", diagnosis)
	}
	if code, _ := call(t, s, http.MethodGet, "/runs/ok-run/fix", nil); code != http.StatusConflict {
		t.Errorf("a succeeded run: status %d, want 409", code)
	}
	if code, _ := call(t, s, http.MethodGet, "/runs/missing/fix", nil); code != http.StatusNotFound {
		t.Errorf("a missing run: status %d, want 404", code)
	}
}

func call(t *testing.T, s *Server, method, path string, body any) (int, []byte) {
	t.Helper()
	data, _ := json.Marshal(body)
	req := httptest.NewRequest(method, path, bytes.NewReader(data))
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}
