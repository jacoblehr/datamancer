package server

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"datamancer/src/backend/domain"
)

// The compare reads id and value. The reference lacks notes (required, not
// read) and tag (not required); the primary lacks memo (not required).
const referenceColumnsRecipe = `version: workflow.v1
name: Reference columns
inputs:
  - id: main
    columns:
      - {name: id, type: integer, required: true}
      - {name: value, type: string, required: true}
      - {name: memo, type: string}
  - id: reference
    columns:
      - {name: id, type: integer, required: true}
      - {name: value, type: string, required: true}
      - {name: notes, type: string, required: true}
      - {name: tag, type: string}
steps:
  - id: compare
    op: compare
    params:
      input: reference
      keys: [{expected: id, actual: id}]
      fields: [{expected: value, actual: value}]
`

const shortFile = "id,value\n1,paid\n"

func referenceWorkflow(t *testing.T) (s *Server, wf domain.Workflow, dir string) {
	t.Helper()
	dir = t.TempDir()
	s, closeServer := lifecycleServer(t, privateDB(t, dir, "metadata.db"))
	t.Cleanup(closeServer)
	var project domain.Project
	lifecycleRequest(t, s, http.MethodPost, "/projects", map[string]string{"name": "Reference"}, &project)
	recipe, reference := filepath.Join(dir, "r.yaml"), filepath.Join(dir, "reference.csv")
	for path, body := range map[string]string{recipe: referenceColumnsRecipe, reference: shortFile} {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	lifecycleRequest(t, s, http.MethodPost, "/workflows/import", map[string]any{"filePath": recipe, "projectId": project.ID}, &wf)
	wf.SelectedInputs = map[string]string{"reference": importForParity(t, s, reference, project.ID).ID}
	if err := s.store.SaveWorkflow(&wf); err != nil {
		t.Fatal(err)
	}
	return s, wf, dir
}

// referenceInbox drops one file in the workflow's inbox.
func referenceInbox(t *testing.T) (*Server, string) {
	t.Helper()
	s, wf, dir := referenceWorkflow(t)
	inbox := filepath.Join(dir, "inbox")
	if err := os.Mkdir(inbox, 0o700); err != nil {
		t.Fatal(err)
	}
	lifecycleRequest(t, s, http.MethodPut, "/workflows/"+wf.ID+"/automation", map[string]any{"enabled": true, "folder": inbox}, nil)
	path := filepath.Join(inbox, "batch.csv")
	if err := os.WriteFile(path, []byte(shortFile), 0o600); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-time.Minute)
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
	return s, wf.ID
}

func requireReferenceEvent(t *testing.T, ev domain.AutomationEvent) {
	t.Helper()
	if ev.Status != domain.AutomationSucceeded || !slices.Equal(ev.LeftOut, []string{"reference.notes"}) ||
		!slices.Equal(ev.FilledEmpty, []string{"memo", "reference.tag"}) {
		t.Fatalf("event: %+v", ev)
	}
}

func TestAppRunScopesReferenceColumns(t *testing.T) {
	s, wf, dir := referenceWorkflow(t)
	main := filepath.Join(dir, "main.csv")
	if err := os.WriteFile(main, []byte(shortFile), 0o600); err != nil {
		t.Fatal(err)
	}
	var run domain.Run
	lifecycleRequest(t, s, http.MethodPost, "/workflows/"+wf.ID+"/run", map[string]any{"inputFiles": map[string]string{
		"main": importForParity(t, s, main, wf.ProjectID).ID, "reference": wf.SelectedInputs["reference"],
	}}, &run)
	s.sched.Wait()
	lifecycleRequest(t, s, http.MethodGet, "/runs/"+run.ID, nil, &run)
	if run.Status != domain.RunStatusSucceeded || !slices.Equal(run.ColumnsLeftOut(), []string{"reference.notes"}) ||
		!slices.Equal(run.ColumnsFilledEmpty(), []string{"memo", "reference.tag"}) {
		t.Fatalf("run: %+v", run)
	}
}

func TestWatchedFolderScopesReferenceColumns(t *testing.T) {
	s, id := referenceInbox(t)
	s.CheckAutomations(t.Context(), time.Now())
	requireReferenceEvent(t, latestEvent(t, s, id))
}

func TestScheduledRunScopesReferenceColumns(t *testing.T) {
	s, id := referenceInbox(t)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.RunAutomations(ctx, 10*time.Millisecond)
	}()
	defer func() { cancel(); <-done }()
	waitForServerCondition(t, 30*time.Second, func() bool {
		a, err := s.store.GetAutomation(id)
		return err == nil && len(a.History) > 0 && a.History[0].Status != domain.AutomationRunning
	})
	requireReferenceEvent(t, latestEvent(t, s, id))
}
