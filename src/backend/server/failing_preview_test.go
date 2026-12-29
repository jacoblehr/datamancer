package server

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"datamancer/src/backend/domain"
)

// A failing rule must not stop the data view: a preview shows what passes
// through it and names it, so a second rule can be written. The run still
// stops, and the failing rows come back with their values, twins together.
func TestPreviewPassesThroughAFailingRule(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	path := filepath.Join(dir, "ids.csv")
	if err := os.WriteFile(path, []byte("id,name\na,one\nb,two\n ,three\na,four\nb,five\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var project domain.Project
	lifecycleRequest(t, s, http.MethodPost, "/projects", map[string]any{"name": "rules"}, &project)
	var dataset domain.Dataset
	lifecycleRequest(t, s, http.MethodPost, "/import", map[string]any{"projectId": project.ID, "source": map[string]any{"type": "file", "filePath": path}}, &dataset)
	var wf domain.Workflow
	lifecycleRequest(t, s, http.MethodPost, "/workflows", map[string]any{"projectId": project.ID, "name": "rules"}, &wf)
	var step domain.WorkflowStep
	lifecycleRequest(t, s, http.MethodPost, "/workflows/"+wf.ID+"/steps", map[string]any{"type": "transform", "name": "ids are unique", "enabled": true,
		"config": map[string]any{"op": "assert", "params": map[string]any{"check": "unique", "columns": []string{"id"}}}}, &step)

	var preview MaterializeResult
	lifecycleRequest(t, s, http.MethodPost, "/workflows/"+wf.ID+"/materialize", map[string]any{"datasetId": dataset.ID, "throughStepId": step.ID}, &preview)
	if preview.FailedCheck == nil || preview.FailedCheck.StepID != step.ID || preview.Dataset.RowCount != 5 {
		t.Fatalf("preview = %+v", preview)
	}

	result, err := s.RunHeadless(t.Context(), `version: workflow.v1
name: rules
steps:
  - {id: by-id, name: Unique IDs, type: transform, op: assert, params: {check: unique, columns: [id]}}
`, path, filepath.Join(dir, "out.csv"))
	if !IsCheckFailed(err) {
		t.Fatalf("run passed: %v", err)
	}
	var sample struct {
		Positions []int64
		Rows      []map[string]any
	}
	lifecycleRequest(t, s, http.MethodGet, "/runs/"+result.Run.ID+"/check-sample?rows=true&limit=100", nil, &sample)
	// The page size is bounded whatever the query says: past 32 bits it is
	// capped, and a negative or non-numeric one takes the default.
	for _, c := range []struct {
		limit string
		want  int
	}{{"4294967297", 100}, {"-1", 10}, {"many", 10}, {"99999999999999999999", 10}} {
		var page struct{ Limit int }
		lifecycleRequest(t, s, http.MethodGet, "/runs/"+result.Run.ID+"/check-sample?limit="+c.limit, nil, &page)
		if page.Limit != c.want {
			t.Errorf("limit=%s: got %d, want %d", c.limit, page.Limit, c.want)
		}
	}
	want := []string{"one", "four", "two", "five"}
	if len(sample.Rows) != len(want) {
		t.Fatalf("sample = %+v", sample)
	}
	for i, name := range want {
		if sample.Rows[i]["name"] != name {
			t.Fatalf("row %d = %v, want %s (%v)", i, sample.Rows[i], name, sample.Positions)
		}
	}
}
