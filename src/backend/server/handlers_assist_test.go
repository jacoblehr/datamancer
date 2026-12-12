package server

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"refinery/src/backend/catalog"
	"refinery/src/backend/generate"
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
		Steps       []catalog.Step        `json:"steps"`
		Expressions catalog.ExpressionDoc `json:"expressions"`
	}
	lifecycleRequest(t, s, http.MethodGet, "/catalog", nil, &cat)
	if len(cat.Steps) != len(catalog.Steps()) || len(cat.Expressions.Functions) == 0 {
		t.Fatalf("catalog: %d steps", len(cat.Steps))
	}
}
