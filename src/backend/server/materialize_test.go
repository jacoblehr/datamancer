package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"datamancer/src/backend/domain"
)

func materializeWorkflow(t *testing.T, s *Server) *domain.Workflow {
	t.Helper()
	wf := &domain.Workflow{ID: "cursor", ProjectID: "project-1", Steps: []domain.WorkflowStep{
		{ID: "trim", Position: 0, Name: "Trim", Type: domain.StepTypeTransform, Enabled: true, Config: domain.StepConfig{"column": "name", "op": "trim"}},
		{ID: "off", Position: 1, Name: "Disabled", Type: domain.StepTypeTransform, Enabled: false, Config: domain.StepConfig{"column": "name", "op": "lowercase"}},
		{ID: "upper", Position: 2, Name: "Upper", Type: domain.StepTypeTransform, Enabled: true, Config: domain.StepConfig{"column": "name", "op": "uppercase"}},
		{ID: "retrim", Position: 3, Name: "Trim again", Type: domain.StepTypeTransform, Enabled: true, Config: domain.StepConfig{"column": "name", "op": "trim"}},
	}}
	if err := s.store.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	return wf
}

func materializeAt(t *testing.T, s *Server, wfID string, body map[string]any) MaterializeResult {
	t.Helper()
	var res MaterializeResult
	lifecycleRequest(t, s, http.MethodPost, "/workflows/"+wfID+"/materialize", body, &res)
	return res
}

func TestMaterializeToggleDoesNotSaveWorkflow(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	wf := materializeWorkflow(t, s)
	path := filepath.Join(dir, "names.csv")
	if err := os.WriteFile(path, []byte("name\nAda\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ds, err := s.importDataset(t.Context(), domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: path}, wf.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	got := materializeAt(t, s, wf.ID, map[string]any{"datasetId": ds.ID, "throughStepId": "end", "toggleStepId": "upper"})
	if got.Applied != 2 || got.Total != 2 {
		t.Fatalf("toggle preview: %+v", got)
	}
	saved, err := s.store.GetWorkflow(wf.ID)
	if err != nil || !saved.Steps[2].Enabled || saved.Version != wf.Version {
		t.Fatalf("saved workflow changed: %+v, %v", saved, err)
	}
}

// The step cursor chains every enabled step before (or through) the selected
// one, skips disabled steps, and reuses the step cache across requests.
func TestMaterializeChainsStepsUpToCursor(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	ds := importLifecycleCSV(t, s, dir)
	wf := materializeWorkflow(t, s)

	first := func(res MaterializeResult) any {
		t.Helper()
		return lifecycleRows(t, s, res.Dataset.ID).Rows[0]["name"]
	}
	input := materializeAt(t, s, wf.ID, map[string]any{"datasetId": ds.ID})
	if input.Applied != 0 || input.Total != 3 || first(input) != " Alice " {
		t.Fatalf("input cursor: %+v %v", input, first(input))
	}
	beforeUpper := materializeAt(t, s, wf.ID, map[string]any{"datasetId": ds.ID, "beforeStepId": "upper"})
	if beforeUpper.Applied != 1 || first(beforeUpper) != "Alice" {
		t.Fatalf("before upper: %+v %v", beforeUpper, first(beforeUpper))
	}
	// A disabled step is a valid cursor: everything enabled before it applies.
	atDisabled := materializeAt(t, s, wf.ID, map[string]any{"datasetId": ds.ID, "throughStepId": "off"})
	if atDisabled.Applied != 1 || atDisabled.Dataset.ID != beforeUpper.Dataset.ID {
		t.Fatalf("disabled cursor did not reuse the cached trim result: %+v", atDisabled)
	}
	end := materializeAt(t, s, wf.ID, map[string]any{"datasetId": ds.ID, "throughStepId": "end"})
	if end.Applied != 3 || first(end) != "ALICE" {
		t.Fatalf("end cursor: %+v %v", end, first(end))
	}
	// An unconfigured step after the cursor (as "Add step" creates) does not
	// block earlier cursors; reaching it reports the configuration problem.
	wf.Steps = append(wf.Steps, domain.WorkflowStep{ID: "blank", Position: 9, Name: "New step", Type: domain.StepTypeTransform, Enabled: true, Config: domain.StepConfig{}})
	if err := s.store.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	if before := materializeAt(t, s, wf.ID, map[string]any{"datasetId": ds.ID, "beforeStepId": "blank"}); before.Applied != 3 || before.Total != 4 {
		t.Fatalf("cursor before an unconfigured step: %+v", before)
	}
	if end.Dataset.Meta[producedByMeta] != producedByPreview {
		t.Fatalf("preview result not tagged for GC: %+v", end.Dataset.Meta)
	}

	// Project listings show imports only; previews and step results are hidden.
	var listed []domain.Dataset
	lifecycleRequest(t, s, http.MethodGet, "/projects/project-1/datasets", nil, &listed)
	if len(listed) != 1 || listed[0].ID != ds.ID {
		t.Fatalf("project datasets include derived data: %+v", listed)
	}
	lifecycleRequest(t, s, http.MethodGet, "/projects/project-1/datasets?all=true", nil, &listed)
	if len(listed) < 3 {
		t.Fatalf("all=true hides derived datasets: %d", len(listed))
	}

	// Stale previews are collected; fresh ones are kept.
	if res, err := s.collectGarbage(context.Background()); err != nil || res.DeletedDatasets != 0 {
		t.Fatalf("fresh previews collected: %+v %v", res, err)
	}
	stale, err := s.store.GetDataset(end.Dataset.ID)
	if err != nil {
		t.Fatal(err)
	}
	stale.CreatedAt = time.Now().Add(-2 * previewKeepAge)
	if err := s.persistDataset(stale); err != nil {
		t.Fatal(err)
	}
	if res, err := s.collectGarbage(context.Background()); err != nil || res.DeletedDatasets == 0 {
		t.Fatalf("stale preview kept: %+v %v", res, err)
	}
}

func TestRunAndPreviewReuseSnapshotsWithoutChangingOrigin(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	wf := materializeWorkflow(t, s)
	first := importLifecycleCSV(t, s, dir)
	second := replayImport(t, s, dir, "next.csv", "name,email\n Dora ,d@example.com\n")
	preview := func(id string) domain.Dataset {
		t.Helper()
		return materializeAt(t, s, wf.ID, map[string]any{"datasetId": id, "throughStepId": "end"}).Dataset
	}
	runOutput := func(id string) string {
		t.Helper()
		run := replayRun(t, s, wf.ID, "main", id, nil)
		if run.Status != domain.RunStatusSucceeded || run.OutputDatasetID == "" {
			t.Fatalf("run failed: status=%s error=%s", run.Status, run.Error)
		}
		return run.OutputDatasetID
	}
	load := func(id string) *domain.Dataset {
		t.Helper()
		ds, err := s.store.GetDataset(id)
		if err != nil {
			t.Fatal(err)
		}
		return ds
	}

	runID := runOutput(first.ID) // also captures the input contract
	if ds := preview(first.ID); ds.ID != runID || ds.Meta[producedByMeta] != producedByRun || load(runID).Meta[producedByMeta] != producedByRun {
		t.Fatalf("preview did not preserve the run snapshot %s: id=%s meta=%v", runID, ds.ID, ds.Meta)
	}

	previewID := preview(second.ID).ID
	if id := runOutput(second.ID); id != previewID {
		t.Fatalf("run output %s did not reuse preview %s", id, previewID)
	}
	stored := load(previewID)
	if stored.Meta[producedByMeta] != producedByPreview {
		t.Fatalf("run changed preview origin: %v", stored.Meta)
	}
	stored.CreatedAt = time.Now().Add(-2 * previewKeepAge)
	if err := s.persistDataset(stored); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CollectGarbage(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(load(previewID).SnapshotPath); err != nil {
		t.Fatalf("cleanup removed a preview snapshot referenced by a run: %v", err)
	}
}

// Previews map a renamed column through the contract's aliases, so the steps
// written against the original names work on next month's file.
func TestMaterializeBindsThroughContractAliases(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	renamed := replayImport(t, s, dir, "next.csv", "customer_name,email\n Dora ,d@example.com\n")
	wf := materializeWorkflow(t, s)
	wf.InputContracts = []domain.InputContract{{ID: "main", Required: true, Schema: []domain.ColumnContract{
		{Name: "name", Type: domain.ColumnTypeString, Required: true, Aliases: []string{"customer_name"}},
		{Name: "email", Type: domain.ColumnTypeString},
	}}}
	if err := s.store.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	before := materializeAt(t, s, wf.ID, map[string]any{"datasetId": renamed.ID, "beforeStepId": "trim"})
	stored, err := s.store.GetDataset(before.Dataset.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Meta[producedByMeta] != producedByPreview || stored.Meta[stepCacheMeta] == "" {
		t.Fatalf("bound preview missing publication metadata: %v", stored.Meta)
	}
	run := &domain.Run{InputFiles: map[string]string{"main": renamed.ID}}
	bound, err := s.prepareInput(t.Context(), run, wf, "main", false, nil, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if bound.ID != stored.ID {
		t.Fatalf("run bound to %s, want preview snapshot %s", bound.ID, stored.ID)
	}

	res := materializeAt(t, s, wf.ID, map[string]any{"datasetId": renamed.ID, "throughStepId": "upper"})
	if !res.Bound || lifecycleRows(t, s, res.Dataset.ID).Rows[0]["name"] != "DORA" {
		t.Fatalf("alias binding: %+v", res)
	}
}

func TestMaterializeRejectsUnknownStepAndMissingReference(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	ds := importLifecycleCSV(t, s, dir)
	wf := materializeWorkflow(t, s)
	wf.Steps = append(wf.Steps, domain.WorkflowStep{ID: "join", Position: 9, Name: "Join", Type: domain.StepTypeTransform, Enabled: true,
		Config: domain.StepConfig{"op": "join", "params": map[string]any{"input": "prices", "on": []string{"name"}}}})
	if err := s.store.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	for body, want := range map[string]string{
		`{"datasetId":"` + ds.ID + `","beforeStepId":"nope"}`:                         "not in this workflow",
		`{"datasetId":"` + ds.ID + `","throughStepId":"end"}`:                         "select a dataset",
		`{"datasetId":"` + ds.ID + `","beforeStepId":"trim","throughStepId":"upper"}`: "not both",
		`{}`: "datasetId is required",
	} {
		req := httptest.NewRequest(http.MethodPost, "/workflows/"+wf.ID+"/materialize", strings.NewReader(body))
		rec := httptest.NewRecorder()
		s.mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%s: %d %s", body, rec.Code, rec.Body.String())
		}
	}
}

// Selected inputs survive reloads without bumping the recipe version, and
// unknown datasets are rejected.
func TestSelectInputsRemembersDatasets(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	ds := importLifecycleCSV(t, s, dir)
	wf := materializeWorkflow(t, s)
	var updated domain.Workflow
	lifecycleRequest(t, s, http.MethodPut, "/workflows/"+wf.ID+"/inputs", map[string]any{
		"inputs": map[string]string{domain.SelectedPrimaryInput: ds.ID, "prices": ""},
	}, &updated)
	if updated.Version != wf.Version || len(updated.SelectedInputs) != 1 || updated.SelectedInputs[domain.SelectedPrimaryInput] != ds.ID {
		t.Fatalf("selection: %+v", updated)
	}
	var reloaded domain.Workflow
	lifecycleRequest(t, s, http.MethodGet, "/workflows/"+wf.ID, nil, &reloaded)
	if reloaded.SelectedInputs[domain.SelectedPrimaryInput] != ds.ID {
		t.Fatalf("selection not persisted: %+v", reloaded.SelectedInputs)
	}
	req := httptest.NewRequest(http.MethodPut, "/workflows/"+wf.ID+"/inputs", strings.NewReader(`{"inputs":{"_primary":"missing"}}`))
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown dataset accepted: %d", rec.Code)
	}
}

// An uncached step's result must not inherit its input's cache key; otherwise
// the next lookup of the earlier step returns this result instead.
func TestUncachedStepDoesNotInheritItsInputsCacheKey(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	input := importLifecycleCSV(t, s, dir)
	trim := domain.TransformSpec{Op: domain.OpTrim, Column: "name"}
	trimmed, err := s.applyDatasetTransform(t.Context(), &input, trim, input.ProjectID, producedByPreview)
	if err != nil {
		t.Fatal(err)
	}
	sql := domain.TransformSpec{Op: domain.OpSQL, Params: map[string]any{"query": "SELECT count(*) AS n FROM input"}}
	counted, err := s.applyDatasetTransform(t.Context(), trimmed, sql, input.ProjectID, producedByPreview)
	if err != nil {
		t.Fatal(err)
	}
	if key := counted.Meta[stepCacheMeta]; key != "" {
		t.Fatalf("sql result inherited cache key %q", key)
	}
	again, err := s.applyDatasetTransform(t.Context(), &input, trim, input.ProjectID, producedByPreview)
	if err != nil {
		t.Fatal(err)
	}
	if again.ID != trimmed.ID {
		t.Fatalf("cached trim resolved to %s (sql result is %s), want %s", again.ID, counted.ID, trimmed.ID)
	}
}
