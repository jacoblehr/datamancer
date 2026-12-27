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

	"datamancer/src/backend/domain"
)

func TestReplaceFromInputRunAndReplay(t *testing.T) {
	dir := t.TempDir()
	desktop, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "metadata.db"))
	cli, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "metadata.db"))
	const original = "id,label,note\nB,stay,1\nA,old,2\nC,keep,3\n"
	const firstRef = "id,replacement\nA,first\nB,stay\n"
	const secondRef = "id,replacement\nA,second\nB,stay\n"
	const badRef = "id,replacement\nA,first\nX,no-match\n"
	read := func(path string) string {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	main := replayImport(t, desktop, dir, "main.csv", original)
	first := replayImport(t, desktop, dir, "first.csv", firstRef)
	second := replayImport(t, desktop, dir, "second.csv", secondRef)
	bad := replayImport(t, desktop, dir, "bad.csv", badRef)
	before := map[string]string{}
	for _, ds := range []domain.Dataset{main, first, second, bad} {
		before[ds.SnapshotPath] = read(ds.SnapshotPath)
	}
	wf := domain.Workflow{}
	lifecycleRequest(t, desktop, http.MethodPost, "/workflows", map[string]string{"name": "Replace labels"}, &wf)
	base := "/workflows/" + wf.ID
	var blank domain.WorkflowStep
	lifecycleRequest(t, desktop, http.MethodPost, base+"/steps", map[string]any{"type": "transform", "name": "New step", "config": map[string]any{}}, &blank)
	config := map[string]any{"op": "replace_from_input", "column": "label", "params": map[string]string{"input": "fix", "key": "id", "value": "replacement"}}
	previewBody := func(referenceID string) map[string]any {
		return map[string]any{"datasetId": main.ID, "references": map[string]string{"fix": referenceID}, "draftReplacement": map[string]any{"stepId": blank.ID, "config": config}}
	}
	for _, reference := range []domain.Dataset{first, second} {
		preview := materializeAt(t, desktop, wf.ID, previewBody(reference.ID))
		if preview.ReplacementRowsChanged == nil || *preview.ReplacementRowsChanged != 1 || preview.Dataset.RowCount != 3 {
			t.Fatalf("preview: %+v", preview)
		}
	}
	stored, err := desktop.store.GetWorkflow(wf.ID)
	if err != nil || len(stored.Steps) != 1 || stored.Steps[0].Config["op"] != nil || len(stored.InputContracts) != 0 {
		t.Fatalf("draft touched saved workflow: %+v, %v", stored, err)
	}
	for _, tc := range []struct{ id, want string }{{bad.ID, "1 keys with no match"}, {"", "needs reference input"}} {
		body, err := json.Marshal(previewBody(tc.id))
		if err != nil {
			t.Fatal(err)
		}
		res := httptest.NewRecorder()
		desktop.mux.ServeHTTP(res, httptest.NewRequest(http.MethodPost, base+"/materialize", bytes.NewReader(body)))
		if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), tc.want) || strings.Contains(res.Body.String(), `"dataset"`) {
			t.Fatalf("failed preview status %d: %s", res.Code, res.Body)
		}
	}
	lifecycleRequest(t, desktop, http.MethodPost, base+"/replacements", map[string]any{"stepId": blank.ID, "referenceId": first.ID, "config": config}, &wf)
	if len(wf.Steps) != 1 || wf.Steps[0].ID != blank.ID || len(wf.InputContracts) != 1 || wf.SelectedInputs["fix"] != first.ID {
		t.Fatalf("saved replacement step: %+v", wf)
	}
	wait := func(run domain.Run) domain.Run {
		t.Helper()
		waitForServerCondition(t, operationTimeout, func() bool {
			lifecycleRequest(t, desktop, http.MethodGet, "/runs/"+run.ID, nil, &run)
			return run.Status == domain.RunStatusSucceeded || run.Status == domain.RunStatusFailed
		})
		return run
	}
	runWith := func(reference string) domain.Run {
		t.Helper()
		var run domain.Run
		lifecycleRequest(t, desktop, http.MethodPost, base+"/run", map[string]any{"inputFiles": map[string]string{"main": main.ID, "fix": reference}}, &run)
		return wait(run)
	}
	checkOutput := func(run domain.Run, filename, want string) {
		t.Helper()
		if run.Status != domain.RunStatusSucceeded || run.OutputDatasetID == "" {
			t.Fatalf("run: %+v", run)
		}
		path := filepath.Join(dir, filename)
		lifecycleRequest(t, desktop, http.MethodPost, "/export", map[string]any{"datasetId": run.OutputDatasetID, "outputPath": path}, nil)
		if got := read(path); got != want {
			t.Fatalf("output %q, want %q", got, want)
		}
	}
	const firstWant = "id,label,note\nB,stay,1\nA,first,2\nC,keep,3\n"
	const secondWant = "id,label,note\nB,stay,1\nA,second,2\nC,keep,3\n"
	firstRun := runWith(first.ID)
	checkOutput(firstRun, "desktop.csv", firstWant)
	lifecycleRequest(t, desktop, http.MethodPut, base+"/inputs", map[string]any{"inputs": map[string]string{domain.SelectedPrimaryInput: main.ID, "fix": second.ID}}, nil)
	secondRun := runWith(second.ID)
	checkOutput(secondRun, "changed.csv", secondWant)
	if firstRun.InputDatasetID != secondRun.InputDatasetID || firstRun.StepDatasetIDs[0] == secondRun.StepDatasetIDs[0] {
		t.Fatal("reference change must invalidate the step cache without changing the primary snapshot")
	}
	var replayed domain.Run
	lifecycleRequest(t, desktop, http.MethodPost, "/runs/"+firstRun.ID+"/replay", nil, &replayed)
	replayed = wait(replayed)
	checkOutput(replayed, "replay.csv", firstWant)
	if replayed.ReplayedFrom != firstRun.ID || replayed.ReferenceInputs["fix"].DatasetID != firstRun.ReferenceInputs["fix"].DatasetID {
		t.Fatalf("replay reference changed: %+v", replayed.ReferenceInputs)
	}
	if rejected := runWith(bad.ID); rejected.Status != domain.RunStatusFailed || rejected.OutputDatasetID != "" || len(rejected.StepDatasetIDs) != 0 || !strings.Contains(rejected.Error, "1 keys with no match") {
		t.Fatalf("bad run: %+v", rejected)
	}

	yaml := workflowRecipe(t, desktop, strings.TrimPrefix(base, "/workflows/"))
	if strings.Contains(yaml, first.ID) || strings.Contains(yaml, second.ID) || strings.Contains(yaml, first.SnapshotPath) {
		t.Fatalf("export is not portable: %s", yaml)
	}
	out := filepath.Join(dir, "cli.csv")
	inputPaths := map[string]string{"": filepath.Join(dir, "main.csv"), "fix": filepath.Join(dir, "first.csv")}
	if _, err := cli.RunHeadlessInputs(t.Context(), yaml, inputPaths, out, HeadlessOptions{}); err != nil || read(out) != firstWant {
		t.Fatalf("headless parity: %v", err)
	}
	inputPaths["fix"] = filepath.Join(dir, "bad.csv")
	result, err := cli.RunHeadlessInputs(t.Context(), yaml, inputPaths, out, HeadlessOptions{})
	if err == nil || !strings.Contains(err.Error(), "1 keys with no match") || result.Run.OutputDatasetID != "" || read(out) != firstWant {
		t.Fatalf("rejection did not preserve accepted export: %v", err)
	}
	delete(inputPaths, "fix")
	if _, err := cli.RunHeadlessInputs(t.Context(), yaml, inputPaths, out, HeadlessOptions{}); err == nil || !strings.Contains(err.Error(), "was not provided") {
		t.Fatalf("missing reference: %v", err)
	}
	// Saving without a stepId appends a separate editable step with its own reference.
	otherConfig := map[string]any{"op": "replace_from_input", "column": "label", "params": map[string]string{"input": "other-fix", "key": "id", "value": "replacement"}}
	lifecycleRequest(t, desktop, http.MethodPost, base+"/replacements", map[string]any{"referenceId": second.ID, "config": otherConfig}, &wf)
	if len(wf.Steps) != 2 || wf.SelectedInputs["other-fix"] != second.ID || wf.SelectedInputs["fix"] != second.ID {
		t.Fatalf("second replacement step replaced existing selection or step: %+v", wf)
	}
	lifecycleRequest(t, desktop, http.MethodDelete, base+"/steps/"+wf.Steps[1].ID, nil, nil)
	lifecycleRequest(t, desktop, http.MethodGet, base, nil, &wf)
	if len(wf.Steps) != 1 || hasInputContract(&wf, "other-fix") || wf.SelectedInputs["fix"] != second.ID {
		t.Fatalf("removing an independent replacement step changed another step: %+v", wf)
	}
	for path, want := range before {
		if read(path) != want {
			t.Fatalf("original immutable snapshot changed: %s", path)
		}
	}
	for file, want := range map[string]string{"main.csv": original, "first.csv": firstRef, "second.csv": secondRef, "bad.csv": badRef} {
		if read(filepath.Join(dir, file)) != want {
			t.Fatalf("source file changed: %s", file)
		}
	}
}

func TestReplaceFromInputDraftInsertsAtChosenPosition(t *testing.T) {
	config := domain.StepConfig{"op": "replace_from_input", "column": "label", "params": map[string]any{"input": "fix", "key": "id", "value": "replacement"}}
	index := 1
	for _, preview := range []bool{true, false} {
		wf := &domain.Workflow{Steps: []domain.WorkflowStep{
			{ID: "before", Position: 0, Enabled: true},
			{ID: "after", Position: 1, Enabled: true},
		}}
		id, err := applyReplacementDraft(wf, replacementDraft{InsertAt: &index, Config: config}, preview)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"before", id, "after"}
		if len(wf.Steps) != len(want) {
			t.Fatalf("got %d steps, want %d", len(wf.Steps), len(want))
		}
		for i, step := range wf.Steps {
			if step.ID != want[i] || step.Position != i {
				t.Fatalf("preview=%t: step %d = %+v, want %q at position %d", preview, i, step, want[i], i)
			}
		}
	}
}

func TestReplaceFromInputDraftNamesOnlyUnnamedSteps(t *testing.T) {
	config := domain.StepConfig{"op": "replace_from_input", "column": "label", "params": map[string]any{"input": "fix", "key": "id", "value": "replacement"}}
	for _, tc := range []struct{ name, want string }{
		{"New step", "Replace label from input"},
		{"", "Replace label from input"},
		{"Fix vendor labels", "Fix vendor labels"},
	} {
		wf := &domain.Workflow{Steps: []domain.WorkflowStep{{ID: "s", Type: domain.StepTypeTransform, Name: tc.name, Enabled: true, Config: domain.StepConfig{}}}}
		if _, err := applyReplacementDraft(wf, replacementDraft{StepID: "s", Config: config}, false); err != nil {
			t.Fatal(err)
		}
		if wf.Steps[0].Name != tc.want {
			t.Errorf("name %q became %q, want %q", tc.name, wf.Steps[0].Name, tc.want)
		}
	}
	wf := &domain.Workflow{Steps: []domain.WorkflowStep{{ID: "s", Type: domain.StepTypeTransform, Config: domain.StepConfig{"op": "trim", "column": "label"}}}}
	if _, err := applyReplacementDraft(wf, replacementDraft{StepID: "s", Config: config}, false); err == nil {
		t.Fatal("a draft replaced a configured step of another operation")
	}
}
