package server

import (
	"net/http"
	"path/filepath"
	"testing"

	"refinery/src/backend/domain"
)

// Re-running a workflow on the same input reuses every step's snapshot;
// changing a step recomputes it. SQL steps are never cached.
func TestStepResultsAreCachedByInputAndSpec(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	ds := importLifecycleCSV(t, s, dir)
	steps := []domain.WorkflowStep{
		{ID: "trim", Position: 0, Type: domain.StepTypeTransform, Enabled: true, Config: domain.StepConfig{"column": "name", "op": "trim"}},
		{ID: "upper", Position: 1, Type: domain.StepTypeTransform, Enabled: true, Config: domain.StepConfig{"column": "name", "op": "uppercase"}},
	}
	wf := &domain.Workflow{ID: "cached", Steps: steps}
	if err := s.store.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	output := func(run domain.Run) string {
		t.Helper()
		if run.Status != domain.RunStatusSucceeded || len(run.Artifacts) != 1 {
			t.Fatalf("run: %+v", run)
		}
		return run.Artifacts[0].Meta["datasetId"].(string)
	}
	first := output(replayRun(t, s, wf.ID, "main", ds.ID, nil))
	snapshots := func() int {
		files, _ := filepath.Glob(filepath.Join(dir, "datasets", "*.parquet"))
		return len(files)
	}
	before := snapshots()
	second := output(replayRun(t, s, wf.ID, "main", ds.ID, nil))
	if second != first {
		t.Fatalf("re-run produced a new output %s, want cached %s", second, first)
	}
	// Binding and both transform steps are reused: nothing new is written.
	if added := snapshots() - before; added != 0 {
		t.Fatalf("re-run wrote %d snapshots", added)
	}

	wf.Steps[1].Config = domain.StepConfig{"column": "name", "op": "lowercase"}
	if err := s.store.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	changed := output(replayRun(t, s, wf.ID, "main", ds.ID, nil))
	if changed == first {
		t.Fatal("changed step reused the old result")
	}
	page := lifecycleRows(t, s, changed)
	if page.Rows[0]["name"] != "alice" {
		t.Fatalf("changed step result: %v", page.Rows[0])
	}

	sqlSpec := domain.TransformSpec{Op: domain.OpSQL, Params: map[string]any{"query": "SELECT name FROM input"}}
	var a, b domain.Dataset
	lifecycleRequest(t, s, http.MethodPost, "/transform/commit", map[string]any{"datasetId": ds.ID, "stepId": "q1", "spec": sqlSpec}, &a)
	lifecycleRequest(t, s, http.MethodPost, "/transform/commit", map[string]any{"datasetId": ds.ID, "stepId": "q2", "spec": sqlSpec}, &b)
	if a.ID == b.ID {
		t.Fatal("SQL steps must not be cached")
	}
}

func TestJoinCommitUsesReferenceDataset(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	orders := replayImport(t, s, dir, "orders.csv", "id,customer\n1,a\n2,b\n3,c\n")
	customers := replayImport(t, s, dir, "customers.csv", "customer,name\na,Ada\nb,Bob\n")
	var joined domain.Dataset
	lifecycleRequest(t, s, http.MethodPost, "/transform/commit", map[string]any{
		"datasetId": orders.ID, "stepId": "join",
		"spec": domain.TransformSpec{Op: domain.OpJoin, Params: map[string]any{"dataset": customers.ID, "on": []string{"customer"}, "how": "left"}},
	}, &joined)
	page := lifecycleRows(t, s, joined.ID)
	if joined.RowCount != 3 || page.Rows[0]["name"] != "Ada" || page.Rows[2]["name"] != nil {
		t.Fatalf("join commit: %+v %v", joined, page.Rows)
	}
}
