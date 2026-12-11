package server

import (
	"net/http"
	"path/filepath"
	"strings"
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
	if len(run.StepMetrics) != len(wf.Steps) {
		t.Fatalf("step metrics: %+v", run.StepMetrics)
	}
	byStep := map[string]domain.StepMetrics{}
	for _, m := range run.StepMetrics {
		byStep[m.StepID] = m
	}
	// Invalid emails are blanked; currency parses cleanly once "USD" is
	// stripped; row-removing steps report rows, not emptied values.
	if byStep["check-email"].NewNulls["email"] == 0 || byStep["parse-amount"].EmptiedValues() != 0 {
		t.Fatalf("value metrics: %+v", run.StepMetrics)
	}
	if d := byStep["dedup"]; d.RowsOut >= d.RowsIn || d.EmptiedValues() != 0 {
		t.Fatalf("dedup metrics: %+v", d)
	}
	if lines := StepWarnings(&run); len(lines) == 0 || !strings.Contains(lines[0], "became empty") {
		t.Fatalf("warnings: %v", lines)
	}
	end := materializeAt(t, s, wf.ID, map[string]any{"datasetId": primary, "references": map[string]string{"prices": prices}, "throughStepId": "end"})
	if end.Dataset.RowCount != 30 || end.Applied != len(wf.Steps) || !end.Bound {
		t.Fatalf("cursor result differs from the run: %+v", end)
	}

	// A cursor before the join compiles without the prices reference.
	refs := map[string]string{"prices": prices}
	if before := materializeAt(t, s, wf.ID, map[string]any{"datasetId": primary, "references": refs, "beforeStepId": "parse-amount"}); before.Applied != 5 {
		t.Fatalf("cursor before the join: %+v", before)
	}

	var overview ProjectOverview
	lifecycleRequest(t, s, http.MethodGet, "/projects/"+installed.Project.ID+"/overview", nil, &overview)
	if overview.Datasets != 5 || len(overview.Workflows) != 1 || overview.Workflows[0].LastRun == nil {
		t.Fatalf("overview: %+v", overview)
	}
	if last := overview.Workflows[0].LastRun; last.Status != domain.RunStatusSucceeded || last.RowsOut != 30 || last.Emptied == 0 || last.Input != "orders-2025-01.csv" {
		t.Fatalf("last run: %+v", last)
	}
	var all []ProjectOverview
	lifecycleRequest(t, s, http.MethodGet, "/projects/overview", nil, &all)
	if len(all) != 1 {
		t.Fatalf("overviews: %d", len(all))
	}

	var again SampleProject
	lifecycleRequest(t, s, http.MethodPost, "/samples/orders", nil, &again)
	if again.Project.ID == installed.Project.ID {
		t.Fatal("installing twice must create a second project")
	}
}

// The other gallery packs install and run on their preselected inputs.
func TestInstallGallerySamplesRun(t *testing.T) {
	cases := map[string]struct{ in, out int64 }{"contacts": {24, 21}, "inventory": {24, 9}}
	for id, want := range cases {
		t.Run(id, func(t *testing.T) {
			s, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "metadata.db"))
			var installed SampleProject
			lifecycleRequest(t, s, http.MethodPost, "/samples/"+id, nil, &installed)
			if installed.Project.Sample != id || len(installed.Workflows) != 1 {
				t.Fatalf("installed: %+v", installed)
			}
			wf := installed.Workflows[0]
			inputs := map[string]string{}
			for key, dataset := range wf.SelectedInputs {
				if key == domain.SelectedPrimaryInput {
					key = "main"
				}
				inputs[key] = dataset
			}
			var run domain.Run
			lifecycleRequest(t, s, http.MethodPost, "/workflows/"+wf.ID+"/run", map[string]any{"inputFiles": inputs}, &run)
			waitForServerCondition(t, 10*time.Second, func() bool {
				lifecycleRequest(t, s, http.MethodGet, "/runs/"+run.ID, nil, &run)
				return run.Status == domain.RunStatusSucceeded || run.Status == domain.RunStatusFailed
			})
			if run.Status != domain.RunStatusSucceeded || run.Metrics.RowsIn != want.in || run.Metrics.RowsOut != want.out {
				t.Fatalf("run: %s %d → %d %s", run.Status, run.Metrics.RowsIn, run.Metrics.RowsOut, run.Error)
			}
		})
	}
	var packs []map[string]any
	s, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "metadata.db"))
	lifecycleRequest(t, s, http.MethodGet, "/samples", nil, &packs)
	if len(packs) != 3 || packs[0]["id"] != "orders" || packs[1]["summary"] == "" {
		t.Fatalf("gallery: %+v", packs)
	}
}
