package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"refinery/src/backend/binding"
	"refinery/src/backend/domain"
)

func replayWorkflow(t *testing.T, s *Server) *domain.Workflow {
	t.Helper()
	wf := &domain.Workflow{ID: "monthly-cleanup", Name: "Monthly customers", ProjectID: "project-1", Steps: []domain.WorkflowStep{
		{ID: "trim", Position: 0, Name: "Trim", Type: domain.StepTypeTransform, Enabled: true,
			Config: domain.StepConfig{"columns": []string{"customerName", "email"}, "op": "trim"}},
		{ID: "lower", Position: 1, Name: "Lowercase emails", Type: domain.StepTypeTransform, Enabled: true,
			Config: domain.StepConfig{"column": "email", "op": "lowercase"}},
		{ID: "display", Position: 2, Name: "Display name", Type: domain.StepTypeTransform, Enabled: true,
			Config: domain.StepConfig{"column": "customerName", "op": "uppercase", "outputColumn": "displayName"}},
	}}
	if err := s.store.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	return wf
}

func replayImport(t *testing.T, s *Server, dir, name, content string) domain.Dataset {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	var ds domain.Dataset
	lifecycleRequest(t, s, http.MethodPost, "/import", map[string]any{"filePath": path, "projectId": "project-1"}, &ds)
	return ds
}

func replayFixture(t *testing.T, s *Server, dir, name string) domain.Dataset {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "replay", name))
	if err != nil {
		t.Fatal(err)
	}
	return replayImport(t, s, dir, name, string(data))
}

func replayBind(t *testing.T, s *Server, workflowID, datasetID string, mappings []domain.ColumnMapping) domain.InputBinding {
	t.Helper()
	body := map[string]any{"workflowId": workflowID, "datasetId": datasetID}
	if mappings != nil {
		body["columnMappings"] = mappings
	}
	var resolved domain.InputBinding
	lifecycleRequest(t, s, http.MethodPost, "/bind", body, &resolved)
	return resolved
}

func replayRun(t *testing.T, s *Server, workflowID, key, datasetID string, approved *domain.InputBinding) domain.Run {
	t.Helper()
	body := map[string]any{"inputFiles": map[string]string{key: datasetID}}
	if approved != nil {
		body["binding"] = approved
	}
	var run domain.Run
	lifecycleRequest(t, s, http.MethodPost, "/workflows/"+workflowID+"/run", body, &run)
	waitForServerCondition(t, 5*time.Second, func() bool {
		lifecycleRequest(t, s, http.MethodGet, "/runs/"+run.ID, nil, &run)
		return run.Status == domain.RunStatusSucceeded || run.Status == domain.RunStatusFailed
	})
	wantEvent := "run.completed"
	if run.Status == domain.RunStatusFailed {
		wantEvent = "run.failed"
	}
	waitForServerCondition(t, 5*time.Second, func() bool {
		events, err := s.store.ListEvents(run.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, event := range events {
			if event["type"] == wantEvent {
				return true
			}
		}
		return false
	})
	return run
}

func TestRecurringFileReplayWithReviewedHeadersAndRestart(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "metadata.db")
	s, closeServer := lifecycleServer(t, dbPath)
	wf := replayWorkflow(t, s)
	original := replayFixture(t, s, dir, "month-1.csv")
	first := replayBind(t, s, wf.ID, original.ID, nil)
	if first.Status != domain.BindingStatusReady || first.ContractID != "main" {
		t.Fatalf("first binding: %+v", first)
	}
	initialRun := replayRun(t, s, wf.ID, "main", original.ID, nil)
	if initialRun.Status != domain.RunStatusSucceeded {
		t.Fatalf("baseline run: %+v", initialRun)
	}
	next := replayFixture(t, s, dir, "month-2.csv")
	proposed := replayBind(t, s, wf.ID, next.ID, nil)
	if proposed.Status != domain.BindingStatusBlocked {
		t.Fatalf("renamed amount must require a decision: %+v", proposed)
	}
	blocked := replayRun(t, s, wf.ID, "main", next.ID, nil)
	if blocked.Status != domain.RunStatusFailed || len(blocked.Artifacts) != 0 {
		t.Fatalf("unreviewed drift should fail without output: %+v", blocked)
	}
	for i := range proposed.ColumnMappings {
		if proposed.ColumnMappings[i].ExpectedName == "amount" {
			proposed.ColumnMappings[i].ActualName = "total"
		}
	}
	approved := replayBind(t, s, wf.ID, next.ID, proposed.ColumnMappings)
	if approved.Status != domain.BindingStatusReady {
		t.Fatalf("reviewed mapping: %+v", approved)
	}
	// Preview/commit and full replay share the same transform implementation.
	fullInput, err := s.loadDataset(t.Context(), next.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	storedWF, err := s.store.GetWorkflow(wf.ID)
	if err != nil {
		t.Fatal(err)
	}
	previewInput, err := binding.Apply(storedWF.InputContracts[0], fullInput, approved)
	if err != nil {
		t.Fatal(err)
	}
	previewInput.ID, previewInput.SourceID, previewInput.SnapshotPath = "preview-bound", next.ID, ""
	s.cacheDataset(previewInput)
	previewID := previewInput.ID
	var lastPreview struct {
		After domain.Dataset `json:"after"`
	}
	for _, step := range wf.Steps {
		body := map[string]any{"datasetId": previewID, "spec": step.Config, "stepId": step.ID}
		lifecycleRequest(t, s, http.MethodPost, "/transform/preview", body, &lastPreview)
		var committed domain.Dataset
		lifecycleRequest(t, s, http.MethodPost, "/transform/commit", body, &committed)
		previewID = committed.ID
	}

	closeServer()
	if err := os.Remove(next.Source.FilePath); err != nil {
		t.Fatal(err)
	}
	s, _ = lifecycleServer(t, dbPath)
	for i := 0; i < 2; i++ {
		run := replayRun(t, s, wf.ID, "main", next.ID, &approved)
		if run.Status != domain.RunStatusSucceeded || run.Binding == nil || run.Binding.DatasetID != next.ID {
			t.Fatalf("approved replay: %+v", run)
		}
		outputID := run.Artifacts[0].Meta["datasetId"].(string)
		path := filepath.Join(dir, "actual.csv")
		lifecycleRequest(t, s, http.MethodPost, "/export", map[string]any{"datasetId": outputID, "outputPath": path}, nil)
		got, _ := os.ReadFile(path)
		want, _ := os.ReadFile(filepath.Join("testdata", "replay", "expected.csv"))
		if !bytes.Equal(got, want) {
			t.Fatalf("export differs from reference:\n%s\nwant:\n%s", got, want)
		}
		actualRows := lifecycleRows(t, s, outputID).Rows
		previewJSON, _ := json.Marshal(lastPreview.After.Rows)
		actualJSON, _ := json.Marshal(actualRows)
		if !bytes.Equal(previewJSON, actualJSON) {
			t.Fatalf("preview and full run differ: %s != %s", previewJSON, actualJSON)
		}
	}
	baseline, _ := s.store.GetWorkflow(wf.ID)
	if baseline.InputContracts[0].Schema[0].Name != "customerName" {
		t.Fatal("rerun replaced the saved baseline with incoming headers")
	}
}

func TestReplayRejectsUnsafeInputsAndUnsupportedPlans(t *testing.T) {
	for _, scenario := range []string{"missing", "type-change", "wrong-contract", "stale-approval", "forged-flags", "script-step", "graph-node"} {
		t.Run(scenario, func(t *testing.T) {
			dir := t.TempDir()
			s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
			wf := replayWorkflow(t, s)
			original := replayFixture(t, s, dir, "month-1.csv")
			ready := replayBind(t, s, wf.ID, original.ID, nil)
			wf, _ = s.store.GetWorkflow(wf.ID)
			input := original
			key := "main"
			var approval *domain.InputBinding
			want := ""
			switch scenario {
			case "missing":
				input = replayImport(t, s, dir, "bad.csv", "email,amount\na@example.com,10\n")
				want = "required column"
			case "type-change", "forged-flags":
				input = replayImport(t, s, dir, "bad.csv", "customerName,email,amount\nAlice,a@example.com,not-a-number\n")
				want = "expects float"
				if scenario == "forged-flags" {
					ready.DatasetID, ready.Status = input.ID, domain.BindingStatusReady
					approval = &ready
				}
			case "wrong-contract":
				key, want = "other", "does not match contract"
			case "stale-approval":
				input = replayFixture(t, s, dir, "month-2.csv")
				approval, want = &ready, "different dataset"
			case "script-step":
				wf.Steps = append(wf.Steps, domain.WorkflowStep{ID: "script", Name: "Custom script", Type: domain.StepTypeScript, Enabled: true})
				if err := s.store.SaveWorkflow(wf); err != nil {
					t.Fatal(err)
				}
				want = "unsupported type"
			case "graph-node":
				if err := s.store.SaveNode(&domain.Node{ID: "node", WorkflowID: wf.ID, Type: domain.NodeTypeTransform, Runtime: domain.RuntimeDuckDB}); err != nil {
					t.Fatal(err)
				}
				want = "graph execution is not supported"
			}
			run := replayRun(t, s, wf.ID, key, input.ID, approval)
			if run.Status != domain.RunStatusFailed || len(run.Artifacts) != 0 || !strings.Contains(run.Error, want) {
				t.Fatalf("unsafe run should fail with %q: %+v", want, run)
			}
		})
	}
}

func TestDeclaredAliasesCanReplayWithoutManualApproval(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	wf := replayWorkflow(t, s)
	original := replayFixture(t, s, dir, "month-1.csv")
	replayBind(t, s, wf.ID, original.ID, nil)
	wf, _ = s.store.GetWorkflow(wf.ID)
	wf.InputContracts[0].Schema[0].Aliases = []string{"customer_name"}
	wf.InputContracts[0].Schema[2].Aliases = []string{"total"}
	if err := s.store.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	next := replayFixture(t, s, dir, "month-2.csv")
	b := replayBind(t, s, wf.ID, next.ID, nil)
	if b.Status != domain.BindingStatusReady {
		t.Fatalf("declared aliases should be ready: %+v", b)
	}
	run := replayRun(t, s, wf.ID, "main", next.ID, nil)
	if run.Status != domain.RunStatusSucceeded {
		t.Fatalf("alias replay: %+v", run)
	}
}
