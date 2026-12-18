package server

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/recipe"
)

func TestBindingQueryOmitsOrdinalWhenSnapshotHasNone(t *testing.T) {
	raw := &domain.Dataset{SnapshotPath: "no-ordinal.parquet", Columns: []domain.Column{{Name: "id"}}}
	contract := domain.InputContract{Schema: []domain.ColumnContract{{Name: "id", Required: true}}}
	resolved := domain.InputBinding{ColumnMappings: []domain.ColumnMapping{{ExpectedName: "id", ActualName: "id"}}}
	query := bindingQuery(raw, contract, resolved)
	if strings.Contains(query, "__datamancer_source_ordinal") {
		t.Fatalf("binding referenced a missing ordinal: %s", query)
	}
}

func TestFirstRunKeepsAcceptedStepsWhenWorkflowIsEdited(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	ds := importLifecycleCSV(t, s, dir)
	var accepted domain.Workflow
	lifecycleRequest(t, s, http.MethodPost, "/workflows", map[string]any{"name": "Customers"}, &accepted)
	url := "/workflows/" + accepted.ID
	lifecycleRequest(t, s, http.MethodPost, url+"/steps", map[string]any{
		"name": "Trim name", "type": "transform", "enabled": true, "config": map[string]any{"op": "trim", "column": "name"},
	}, nil)
	lifecycleRequest(t, s, http.MethodGet, url, nil, &accepted)

	// Model an edit after the handler reads the workflow but before the queued run binds its input.
	lifecycleRequest(t, s, http.MethodPost, url+"/steps", map[string]any{
		"name": "Capitalize name", "type": "transform", "enabled": true, "config": map[string]any{"op": "uppercase", "column": "name"},
	}, nil)
	run := &domain.Run{
		ID: "attempt", WorkflowID: accepted.ID, Status: domain.RunStatusRunning, StartedAt: time.Now(),
		InputFiles: map[string]string{"main": ds.ID},
	}
	if err := s.store.SaveRun(run); err != nil {
		t.Fatal(err)
	}
	if err := s.executeRun(t.Context(), run, &accepted); err != nil {
		t.Fatal(err)
	}
	if len(run.StepMetrics) != 1 {
		t.Fatalf("executed %d steps, want only the accepted trim step", len(run.StepMetrics))
	}
	captured, err := recipe.Unmarshal(run.Provenance.Recipe)
	if err != nil {
		t.Fatal(err)
	}
	if len(captured.Steps) != 1 || len(captured.InputContracts) != 1 || run.Provenance.Snapshots["main"] != ds.ID {
		t.Fatalf("recorded recipe does not describe the executed plan and input: %+v", run.Provenance)
	}
	var latest domain.Workflow
	lifecycleRequest(t, s, http.MethodGet, url, nil, &latest)
	if len(latest.Steps) != 2 || !latest.Steps[1].Enabled || len(latest.InputContracts) != 1 || latest.InputContracts[0].Schema[0].Name != "name" {
		t.Fatalf("capture lost the newer edit or failed to save the input contract: %+v", latest)
	}
}

func TestInputCaptureMergesOnlyCompatibleSlots(t *testing.T) {
	s, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "metadata.db"))
	var original domain.Workflow
	lifecycleRequest(t, s, http.MethodPost, "/workflows", map[string]any{"name": "Orders"}, &original)
	original.Steps = []domain.WorkflowStep{{
		ID: "join", Type: domain.StepTypeTransform, Enabled: true,
		Config: map[string]any{"op": "join", "params": map[string]any{"input": "prices"}},
	}}
	first := domain.Dataset{Name: "Orders", Columns: []domain.Column{{Name: "sku", Type: domain.ColumnTypeString}}}
	drifted := domain.Dataset{Name: "Changed", Columns: []domain.Column{{Name: "other", Type: domain.ColumnTypeString}}}

	firstRun, secondRun := original, original
	if _, err := s.ensureInputContract(t.Context(), &firstRun, &first, "main", false); err != nil {
		t.Fatal(err)
	}
	contract, err := s.ensureInputContract(t.Context(), &secondRun, &drifted, "main", false)
	if err != nil || contract.Schema[0].Name != "sku" {
		t.Fatalf("second capture should reuse the persisted schema: %+v, %v", contract, err)
	}
	// The saved version no longer uses prices; don't append a second primary contract.
	contract, err = s.ensureInputContract(t.Context(), &firstRun, &first, "prices", true)
	if err != nil || contract.ID != "prices" {
		t.Fatalf("old run still needs a reference contract: %+v, %v", contract, err)
	}
	latest, err := s.store.GetWorkflow(original.ID)
	if err != nil {
		t.Fatal(err)
	}
	if latest.Version != original.Version+1 || len(latest.InputContracts) != 1 || len(firstRun.InputContracts) != 2 {
		t.Fatalf("only the initial primary capture should change the saved recipe: %+v", latest)
	}
}
