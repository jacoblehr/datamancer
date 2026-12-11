package server

import (
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"refinery/src/backend/domain"
)

// Installing the orders sample gives a project whose workflow runs on its
// preselected inputs exactly like the headless walkthrough (39 → 30 rows),
// and whose step cursor shows the same result.
func TestInstallOrdersSampleRunsLikeTheWalkthrough(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	var installed SampleProject
	lifecycleRequest(t, s, http.MethodPost, "/samples/orders", nil, &installed)
	if installed.Project.Sample != "orders" || len(installed.Datasets) != 5 || len(installed.Workflows) != 1 {
		t.Fatalf("installed: %+v", installed)
	}
	wf := installed.Workflows[0]
	primary, prices := wf.SelectedInputs[domain.SelectedPrimaryInput], wf.SelectedInputs["prices"]
	if wf.ProjectID != installed.Project.ID || primary == "" || prices == "" {
		t.Fatalf("workflow inputs: %+v", wf)
	}
	var listed []domain.Dataset
	lifecycleRequest(t, s, http.MethodGet, "/projects/"+installed.Project.ID+"/datasets", nil, &listed)
	if len(listed) != 5 {
		t.Fatalf("project datasets: %d", len(listed))
	}

	var run domain.Run
	lifecycleRequest(t, s, http.MethodPost, "/workflows/"+wf.ID+"/run", map[string]any{"inputFiles": map[string]string{"main": primary, "prices": prices}}, &run)
	waitForServerCondition(t, 10*time.Second, func() bool {
		lifecycleRequest(t, s, http.MethodGet, "/runs/"+run.ID, nil, &run)
		return run.Status == domain.RunStatusSucceeded || run.Status == domain.RunStatusFailed
	})
	if run.Status != domain.RunStatusSucceeded || run.Metrics.RowsIn != 39 || run.Metrics.RowsOut != 30 {
		t.Fatalf("sample run: status %s, %d → %d, %s", run.Status, run.Metrics.RowsIn, run.Metrics.RowsOut, run.Error)
	}
	end := materializeAt(t, s, wf.ID, map[string]any{"datasetId": primary, "references": map[string]string{"prices": prices}, "throughStepId": "end"})
	if end.Dataset.RowCount != 30 || end.Applied != len(wf.Steps) || !end.Bound {
		t.Fatalf("cursor result differs from the run: %+v", end)
	}

	var again SampleProject
	lifecycleRequest(t, s, http.MethodPost, "/samples/orders", nil, &again)
	if again.Project.ID == installed.Project.ID {
		t.Fatal("installing twice must create a second project")
	}
}
