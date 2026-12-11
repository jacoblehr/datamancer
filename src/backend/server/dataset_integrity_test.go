package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"refinery/src/backend/domain"
)

func TestCSVSnapshotIgnoresLaterSourceChanges(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "refinery.db"))
	ds := importLifecycleCSV(t, s, dir)
	if err := os.WriteFile(ds.Source.FilePath, []byte("name,email\nReplacement,other@example.com\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for i := 0; i <= maxDatasetCacheSize; i++ {
		s.cacheDataset(&domain.Dataset{ID: fmt.Sprintf("evict-%d", i)})
	}
	got := lifecycleRows(t, s, ds.ID)
	if got.Total != 3 || len(got.Rows) != 3 || got.Rows[0]["name"] != " Alice " {
		t.Fatalf("source replacement changed captured input: %+v", got)
	}
}

func TestMissingSnapshotFailsInsteadOfReturningEmptyData(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "refinery.db")
	s, closeServer := lifecycleServer(t, dbPath)
	ds := importLifecycleCSV(t, s, dir)
	closeServer()
	if err := os.Remove(ds.SnapshotPath); err != nil {
		t.Fatal(err)
	}
	s, _ = lifecycleServer(t, dbPath)
	for _, path := range []string{"/datasets/" + ds.ID, "/datasets/" + ds.ID + "/rows", "/profile/" + ds.ID} {
		method := http.MethodGet
		if path == "/profile/"+ds.ID {
			method = http.MethodPost
		}
		rec := httptest.NewRecorder()
		s.mux.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("%s: status %d, want 500: %s", path, rec.Code, rec.Body.String())
		}
	}
}

func TestCommitDoesNotPublishWhenPersistenceFails(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "refinery.db"))
	ds := importLifecycleCSV(t, s, dir)
	if err := s.store.Close(); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{"datasetId": ds.ID, "stepId": "trim-name",
		"spec": map[string]any{"column": "name", "op": "trim"}})
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transform/commit", bytes.NewReader(body)))
	if rec.Code != http.StatusInternalServerError || len(s.datasets) != 1 || len(s.snapshots) != 0 {
		t.Fatalf("failed commit was published: status %d, datasets %d, undo snapshots %d", rec.Code, len(s.datasets), len(s.snapshots))
	}
}

func TestEmptyTransformSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "refinery.db")
	s, closeServer := lifecycleServer(t, dbPath)
	ds := importLifecycleCSV(t, s, dir)
	var empty domain.Dataset
	lifecycleRequest(t, s, http.MethodPost, "/transform/commit", map[string]any{"datasetId": ds.ID,
		"spec": map[string]any{"op": "slice_rows", "params": map[string]any{"start": 0, "end": 0}}}, &empty)
	closeServer()
	s, _ = lifecycleServer(t, dbPath)
	rows := lifecycleRows(t, s, empty.ID)
	if rows.Total != 0 || len(rows.Rows) != 0 {
		t.Fatalf("empty result restored original data: %+v", rows)
	}
	var meta domain.Dataset
	lifecycleRequest(t, s, http.MethodGet, "/datasets/"+empty.ID, nil, &meta)
	if len(meta.Columns) != 2 || meta.ProjectID != ds.ProjectID {
		t.Fatalf("empty result lost schema/project: %+v", meta)
	}
}

func TestRunUsesCompleteTransformSpec(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "refinery.db"))
	ds := importLifecycleCSV(t, s, dir)
	wf := &domain.Workflow{ID: "wf-spec", ProjectID: ds.ProjectID, Steps: []domain.WorkflowStep{
		{ID: "trim", Type: domain.StepTypeTransform, Enabled: true,
			Config: domain.StepConfig{"columns": []string{"name", "email"}, "op": "trim"}},
		{ID: "copy", Type: domain.StepTypeTransform, Enabled: true,
			Config: domain.StepConfig{"column": "name", "op": "uppercase", "outputColumn": "upper_name"}},
	}}
	if err := s.store.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	run := &domain.Run{ID: "run-spec", WorkflowID: wf.ID, InputFiles: map[string]string{"input": ds.ID}}
	if err := s.executeRun(context.Background(), run, wf); err != nil {
		t.Fatal(err)
	}
	outputID := run.Artifacts[0].Meta["datasetId"].(string)
	got := lifecycleRows(t, s, outputID)
	if got.Rows[0]["name"] != "Alice" || got.Rows[0]["upper_name"] != "ALICE" {
		t.Fatalf("run ignored full transform spec: %+v", got.Rows)
	}
	output, err := s.store.GetDataset(outputID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.store.GetDataset(output.SourceID); err != nil {
		t.Fatalf("intermediate lineage target was not persisted: %v", err)
	}
}

func TestIdentityRunDoesNotOverwriteInput(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "refinery.db"))
	ds := importLifecycleCSV(t, s, dir)
	wf := &domain.Workflow{ID: "identity", ProjectID: "other-project"}
	if err := s.store.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	run := &domain.Run{ID: "identity-run", WorkflowID: wf.ID, InputFiles: map[string]string{"input": ds.ID}}
	if err := s.executeRun(context.Background(), run, wf); err != nil {
		t.Fatal(err)
	}
	outputID := run.Artifacts[0].Meta["datasetId"].(string)
	if outputID == ds.ID {
		t.Fatal("identity run reused input ID")
	}
	original, err := s.store.GetDataset(ds.ID)
	if err != nil || original.ProjectID != ds.ProjectID || original.SnapshotPath != ds.SnapshotPath {
		t.Fatalf("identity run overwrote input: %+v, %v", original, err)
	}
}

func TestRunRejectsAmbiguousMultipleInputs(t *testing.T) {
	s, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "refinery.db"))
	run := &domain.Run{ID: "multi-input", InputFiles: map[string]string{"a": "missing-a.csv", "b": "missing-b.csv"}}
	if err := s.executeRun(context.Background(), run, &domain.Workflow{}); err == nil || run.Status != domain.RunStatusFailed {
		t.Fatalf("multi-input run should fail explicitly: %+v, %v", run, err)
	}
}

func TestScheduledRunPublishesDurableOutput(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "refinery.db"))
	ds := importLifecycleCSV(t, s, dir)
	wf := &domain.Workflow{ID: "scheduled", ProjectID: ds.ProjectID, Name: "Scheduled cleanup", Steps: []domain.WorkflowStep{{
		ID: "trim", Type: domain.StepTypeTransform, Enabled: true,
		Config: domain.StepConfig{"column": "name", "op": "trim"},
	}}}
	if err := s.store.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	var started domain.Run
	lifecycleRequest(t, s, http.MethodPost, "/workflows/"+wf.ID+"/run", map[string]any{"inputFiles": map[string]string{"input": ds.ID}}, &started)
	var finished domain.Run
	waitForServerCondition(t, 5*time.Second, func() bool {
		lifecycleRequest(t, s, http.MethodGet, "/runs/"+started.ID, nil, &finished)
		return finished.Status == domain.RunStatusSucceeded || finished.Status == domain.RunStatusFailed
	})
	if finished.Status != domain.RunStatusSucceeded || finished.Metrics.RowsOut != 3 || len(finished.Artifacts) != 1 {
		t.Fatalf("scheduled run: %+v", finished)
	}
	id := finished.Artifacts[0].Meta["datasetId"].(string)
	if _, err := s.store.GetDataset(id); err != nil {
		t.Fatalf("scheduled output was not persisted: %v", err)
	}
	waitForServerCondition(t, 5*time.Second, func() bool {
		events, err := s.store.ListExecutionEvents(started.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, event := range events {
			if event["type"] == "run.completed" {
				return true
			}
		}
		return false
	})
}
