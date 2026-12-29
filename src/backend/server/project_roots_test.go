package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/recipe"
)

// A project is a folder: workflows/ holds one recipe file per workflow and
// datasets/ the project's data. The file is what the workflow is.
func TestProjectFolderHoldsRecipeFiles(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	root := filepath.Join(dir, "Orders")
	var project domain.Project
	lifecycleRequest(t, s, http.MethodPost, "/projects", map[string]any{"directory": root}, &project)
	if project.Name != "Orders" || project.Directory != root {
		t.Fatalf("project: %+v", project)
	}
	for _, sub := range []string{"workflows", "datasets"} {
		if info, err := os.Stat(filepath.Join(root, sub)); err != nil || !info.IsDir() {
			t.Fatalf("%s folder missing: %v", sub, err)
		}
	}
	// Encoded, because Windows paths contain backslashes.
	again, err := json.Marshal(map[string]string{"directory": root})
	if err != nil {
		t.Fatal(err)
	}
	if code := httptestDo(s, http.MethodPost, "/projects", string(again)); code != http.StatusUnprocessableEntity {
		t.Fatalf("a second project on the same folder: %d", code)
	}
	if code := httptestDo(s, http.MethodPost, "/projects", `{"directory":"relative/path"}`); code != http.StatusUnprocessableEntity {
		t.Fatalf("a relative folder: %d", code)
	}

	var wf domain.Workflow
	lifecycleRequest(t, s, http.MethodPost, "/workflows", map[string]any{"name": "Monthly clean", "projectId": project.ID}, &wf)
	want := filepath.Join(root, "workflows", "monthly-clean.recipe.yaml")
	if wf.RecipePath != want {
		t.Fatalf("recipe path %q, want %q", wf.RecipePath, want)
	}
	url := "/workflows/" + wf.ID
	lifecycleRequest(t, s, http.MethodPost, url+"/steps", map[string]any{
		"name": "Trim", "type": "transform", "config": map[string]any{"op": "trim", "column": "name"},
	}, nil)
	text, err := os.ReadFile(want)
	if err != nil || !strings.Contains(string(text), "op: trim") {
		t.Fatalf("recipe file after adding a step: %q %v", text, err)
	}

	// An edit made outside the app is what the app shows and runs.
	edited := strings.Replace(string(text), "op: trim", "op: lowercase", 1)
	if err := os.WriteFile(want, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	var current domain.Workflow
	lifecycleRequest(t, s, http.MethodGet, url, nil, &current)
	if len(current.Steps) != 1 || current.Steps[0].Config["op"] != "lowercase" {
		t.Fatalf("external edit not read: %+v", current.Steps)
	}

	// A broken file stops the workflow from opening or running, but it is
	// still listed with the reason so it can be fixed.
	if err := os.WriteFile(want, []byte("version: workflow.v1\nsteps: [\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := httptestDo(s, http.MethodGet, url, ""); code < 400 {
		t.Fatalf("a broken recipe file opened: %d", code)
	}
	var listed []domain.Workflow
	lifecycleRequest(t, s, http.MethodGet, "/projects/"+project.ID+"/workflows", nil, &listed)
	if len(listed) != 1 || !strings.Contains(listed[0].RecipeError, "monthly-clean.recipe.yaml") {
		t.Fatalf("listing: %+v", listed)
	}

	// Deleting a workflow deletes its file; deleting the project keeps the folder.
	if err := os.WriteFile(want, text, 0o644); err != nil {
		t.Fatal(err)
	}
	lifecycleRequest(t, s, http.MethodDelete, url, nil, nil)
	if _, err := os.Stat(want); !os.IsNotExist(err) {
		t.Fatalf("recipe file kept after deleting the workflow: %v", err)
	}
	lifecycleRequest(t, s, http.MethodDelete, "/projects/"+project.ID, nil, nil)
	if _, err := os.Stat(filepath.Join(root, "datasets")); err != nil {
		t.Fatalf("deleting the project removed its folder: %v", err)
	}
}

func TestWorkflowStorageFieldsAreServerOwned(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	var owner, other domain.Project
	lifecycleRequest(t, s, http.MethodPost, "/projects", map[string]any{"directory": filepath.Join(dir, "owner")}, &owner)
	lifecycleRequest(t, s, http.MethodPost, "/projects", map[string]any{"directory": filepath.Join(dir, "other")}, &other)
	unrelated := filepath.Join(other.WorkflowsDir(), "unrelated.recipe.yaml")
	var wf domain.Workflow
	lifecycleRequest(t, s, http.MethodPost, "/workflows", map[string]any{
		"name": "Original", "projectId": owner.ID, "recipePath": unrelated,
	}, &wf)
	path := filepath.Join(owner.WorkflowsDir(), "original.recipe.yaml")
	if wf.RecipePath != path {
		t.Fatalf("created recipe path = %q, want %q", wf.RecipePath, path)
	}
	lifecycleRequest(t, s, http.MethodPut, "/workflows/"+wf.ID, map[string]any{
		"name": "Renamed", "recipePath": unrelated, "projectId": other.ID,
	}, &wf)
	if wf.RecipePath != path || wf.ProjectID != owner.ID || wf.Name != "Renamed" {
		t.Fatalf("update changed storage identity or failed to rename: %+v", wf)
	}
	if _, err := os.Stat(unrelated); !os.IsNotExist(err) {
		t.Fatalf("unexpected recipe at unowned path: %v", err)
	}
}

func TestProjectRecipeScanSkipsSymlink(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	root := filepath.Join(dir, "project")
	if err := os.MkdirAll(filepath.Join(root, "workflows"), 0o700); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(dir, "other.recipe.yaml")
	if err := os.WriteFile(outside, []byte("version: workflow.v1\nname: Outside\nsteps: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "workflows", "linked.recipe.yaml")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	var project domain.Project
	lifecycleRequest(t, s, http.MethodPost, "/projects", map[string]any{"directory": root}, &project)
	var workflows []domain.Workflow
	lifecycleRequest(t, s, http.MethodGet, "/projects/"+project.ID+"/workflows", nil, &workflows)
	if len(workflows) != 0 {
		t.Fatalf("unexpected adopted recipes: %+v", workflows)
	}
}

// Opening a folder that already has recipes (a git clone) brings them in as
// workflows, without rewriting the files.
func TestProjectAdoptsRecipeFilesInItsFolder(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	root := filepath.Join(dir, "clone")
	recipe := "# kept as written\nversion: workflow.v1\nname: Cloned\nsteps:\n  - {id: t, op: trim, column: name}\n"
	if err := os.MkdirAll(filepath.Join(root, "workflows"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "workflows", "cloned.recipe.yaml")
	if err := os.WriteFile(path, []byte(recipe), 0o644); err != nil {
		t.Fatal(err)
	}
	var project domain.Project
	lifecycleRequest(t, s, http.MethodPost, "/projects", map[string]any{"directory": root}, &project)
	var listed []domain.Workflow
	lifecycleRequest(t, s, http.MethodGet, "/projects/"+project.ID+"/workflows", nil, &listed)
	if len(listed) != 1 || listed[0].Name != "Cloned" || listed[0].RecipePath != path || len(listed[0].Steps) != 1 {
		t.Fatalf("adopted: %+v", listed)
	}
	if got, _ := os.ReadFile(path); string(got) != recipe {
		t.Fatalf("adopting rewrote the file: %q", got)
	}
}

// Projects from before project folders get one on the next start, with their
// workflows written as recipe files.
func TestExistingProjectsGetAFolderOnStart(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "metadata.db")
	s, closeServer := lifecycleServer(t, db)
	old := &domain.Project{Name: "Old project"}
	if err := s.store.SaveProject(old); err != nil {
		t.Fatal(err)
	}
	if err := s.store.SaveWorkflow(&domain.Workflow{Name: "Legacy", ProjectID: old.ID}); err != nil {
		t.Fatal(err)
	}
	closeServer()
	s, _ = lifecycleServer(t, db)
	p, err := s.store.GetProject(old.ID)
	if err != nil || p.Directory != filepath.Join(os.Getenv("DATAMANCER_PROJECTS_DIR"), "Old project") {
		t.Fatalf("project folder: %+v %v", p, err)
	}
	if _, err := os.Stat(filepath.Join(p.Directory, "workflows", "legacy.recipe.yaml")); err != nil {
		t.Fatalf("recipe file not written: %v", err)
	}
}

// A sample's data files land in its project's datasets folder and its
// recipes in workflows.
func TestSampleInstallsIntoAProjectFolder(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	rec := newRecorder()
	s.mux.ServeHTTP(rec, httptestRequest(http.MethodPost, "/samples/orders", ""))
	if rec.Code != http.StatusCreated {
		t.Fatalf("install: %d %s", rec.Code, rec.Body)
	}
	var sample SampleProject
	if err := json.Unmarshal(rec.Body.Bytes(), &sample); err != nil {
		t.Fatal(err)
	}
	root := sample.Project.Directory
	if sample.Dir != filepath.Join(root, "datasets") {
		t.Fatalf("sample data dir %q", sample.Dir)
	}
	if files, _ := os.ReadDir(sample.Dir); len(files) == 0 {
		t.Fatal("no data files in datasets/")
	}
	for _, wf := range sample.Workflows {
		if filepath.Dir(wf.RecipePath) != filepath.Join(root, "workflows") {
			t.Fatalf("recipe outside workflows/: %q", wf.RecipePath)
		}
		if _, err := os.Stat(wf.RecipePath); err != nil {
			t.Fatal(err)
		}
	}
}

// workflowRecipe is the recipe text the CLI would run for a workflow: its
// recipe file, or the encoded definition for a workflow outside a project.
func workflowRecipe(t *testing.T, s *Server, id string) string {
	t.Helper()
	wf, err := s.store.GetWorkflow(id)
	if err != nil {
		t.Fatal(err)
	}
	if wf.RecipePath != "" {
		text, err := os.ReadFile(wf.RecipePath)
		if err != nil {
			t.Fatal(err)
		}
		return string(text)
	}
	text, err := recipe.Marshal(wf)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func TestDefaultProjectFolderNames(t *testing.T) {
	base := t.TempDir()
	t.Setenv("DATAMANCER_PROJECTS_DIR", base)
	// A device name is only reserved on Windows.
	deviceName := "NUL"
	if runtime.GOOS == "windows" {
		deviceName = "Project"
	}
	for name, want := range map[string]string{
		"Sample: monthly orders": "Sample monthly orders",
		"a/b\\c":                 "a b c",
		"  ":                     "Project",
		"..":                     "Project",
		".":                      "Project",
		"NUL":                    deviceName,
	} {
		if got, err := defaultProjectRoot(name); err != nil || got != filepath.Join(base, want) {
			t.Errorf("%q: %q %v, want %q", name, got, err, want)
		}
	}
}
