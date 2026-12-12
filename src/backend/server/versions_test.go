package server

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"refinery/src/backend/domain"
	"refinery/src/backend/store"
)

// Each recipe change is kept as a version; restoring one brings back its
// steps as a new version, and old recipes can be read as YAML.
func TestWorkflowVersionsListDiffAndRestore(t *testing.T) {
	s, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "metadata.db"))
	var wf domain.Workflow
	lifecycleRequest(t, s, http.MethodPost, "/workflows", map[string]any{"name": "Orders"}, &wf)
	lifecycleRequest(t, s, http.MethodPost, "/workflows/"+wf.ID+"/steps",
		map[string]any{"name": "Trim name", "type": "transform", "config": map[string]any{"op": "trim", "column": "name"}}, nil)
	lifecycleRequest(t, s, http.MethodPost, "/workflows/"+wf.ID+"/steps",
		map[string]any{"name": "Upper name", "type": "transform", "config": map[string]any{"op": "uppercase", "column": "name"}}, nil)

	var versions []store.WorkflowVersion
	lifecycleRequest(t, s, http.MethodGet, "/workflows/"+wf.ID+"/versions", nil, &versions)
	if len(versions) != 3 || versions[0].Version != 3 || versions[0].StepCount != 2 || versions[2].StepCount != 0 {
		t.Fatalf("versions = %+v", versions)
	}

	var v2 struct {
		Version int    `json:"version"`
		Recipe  string `json:"recipe"`
	}
	lifecycleRequest(t, s, http.MethodGet, "/workflows/"+wf.ID+"/versions/2/recipe", nil, &v2)
	if v2.Version != 2 || !strings.Contains(v2.Recipe, "Trim name") || strings.Contains(v2.Recipe, "Upper name") {
		t.Fatalf("version 2 recipe: %+v", v2)
	}

	path := "/workflows/" + wf.ID + "/versions/2/restore"
	stale := httptest.NewRecorder()
	s.mux.ServeHTTP(stale, httptest.NewRequest(http.MethodPost, path+"?expectedVersion=2", nil))
	if stale.Code != http.StatusConflict {
		t.Fatalf("stale restore: %d %s", stale.Code, stale.Body.String())
	}
	var restored domain.Workflow
	lifecycleRequest(t, s, http.MethodPost, path+"?expectedVersion=3", nil, &restored)
	if restored.Version != 4 || len(restored.Steps) != 1 || restored.Steps[0].Name != "Trim name" {
		t.Fatalf("restored = %+v", restored)
	}
	lifecycleRequest(t, s, http.MethodGet, "/workflows/"+wf.ID+"/versions", nil, &versions)
	if len(versions) != 4 || versions[0].StepCount != 1 {
		t.Fatalf("versions after restore = %+v", versions)
	}

	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/workflows/"+wf.ID+"/versions/99/restore", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("restore missing version: %d", rec.Code)
	}
}

// insertAt places a new step in one recipe version instead of append+reorder.
func TestAddStepInsertAtIsOneVersion(t *testing.T) {
	s, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "metadata.db"))
	var wf domain.Workflow
	lifecycleRequest(t, s, http.MethodPost, "/workflows", map[string]any{"name": "Orders"}, &wf)
	for _, name := range []string{"First", "Last"} {
		lifecycleRequest(t, s, http.MethodPost, "/workflows/"+wf.ID+"/steps",
			map[string]any{"name": name, "type": "transform", "config": map[string]any{}}, nil)
	}
	var created domain.WorkflowStep
	lifecycleRequest(t, s, http.MethodPost, "/workflows/"+wf.ID+"/steps",
		map[string]any{"name": "Middle", "type": "transform", "config": map[string]any{}, "insertAt": 1}, &created)
	if created.Position != 1 {
		t.Fatalf("created position = %d", created.Position)
	}
	var got domain.Workflow
	lifecycleRequest(t, s, http.MethodGet, "/workflows/"+wf.ID, nil, &got)
	var names []string
	for i, step := range got.Steps {
		if step.Position != i {
			t.Fatalf("step %q position %d at index %d", step.Name, step.Position, i)
		}
		names = append(names, step.Name)
	}
	if strings.Join(names, ",") != "First,Middle,Last" || got.Version != 4 {
		t.Fatalf("steps %v version %d", names, got.Version)
	}
}
