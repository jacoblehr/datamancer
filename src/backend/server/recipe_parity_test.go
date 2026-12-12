package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"refinery/src/backend/backup"
	"refinery/src/backend/domain"
)

func TestDesktopRecipeExportMatchesHeadlessAcrossMonths(t *testing.T) {
	dir := t.TempDir()
	desktop, closeDesktop := lifecycleServer(t, filepath.Join(t.TempDir(), backup.DatabaseName))
	headless, _ := lifecycleServer(t, filepath.Join(t.TempDir(), backup.DatabaseName))
	write := func(name, contents string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	read := func(path string) []byte {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	original := write("original.recipe.yaml", `version: workflow.v1
name: Monthly order export
inputs:
  - id: orders
    columns:
      - {name: sku, type: string, required: true}
      - {name: qty, type: integer, required: true, aliases: [quantity]}
  - id: prices
    columns:
      - {name: sku, type: string, required: true, aliases: [code]}
      - {name: unit_price, type: integer, required: true}
steps:
  - {id: join, type: transform, op: join, params: {input: prices, on: [sku], how: left}}
`)
	var project domain.Project
	lifecycleRequest(t, desktop, http.MethodPost, "/projects", map[string]string{"name": "Orders"}, &project)
	var workflow domain.Workflow
	lifecycleRequest(t, desktop, http.MethodPost, "/workflows/import", map[string]string{"filePath": original, "projectId": project.ID}, &workflow)
	if workflow.ID == "" || workflow.ProjectID != project.ID || workflow.Version != 1 {
		t.Fatalf("recipe is not a new workflow in the target project: %+v", workflow)
	}
	exported := filepath.Join(dir, "exported.recipe.yml")
	lifecycleRequest(t, desktop, http.MethodPost, "/workflows/"+workflow.ID+"/export", map[string]string{"outputPath": exported}, nil)
	yaml := string(read(exported))
	var first domain.Run
	for _, month := range []struct{ name, orders, prices, want string }{
		{"jan", "sku,qty\nA,2\nB,1\n", "sku,unit_price\nA,10\nB,20\n", "sku,qty,unit_price\nA,2,10\nB,1,20\n"},
		{"feb", "sku,quantity\nB,3\nC,4\n", "code,unit_price\nA,11\nB,21\nC,31\nD,41\n", "sku,qty,unit_price\nB,3,21\nC,4,31\n"},
	} {
		ordersFile := write(month.name+"-orders.csv", month.orders)
		pricesFile := write(month.name+"-prices.csv", month.prices)
		var orders, prices domain.Dataset
		lifecycleRequest(t, desktop, http.MethodPost, "/import", map[string]string{"filePath": ordersFile, "projectId": project.ID}, &orders)
		lifecycleRequest(t, desktop, http.MethodPost, "/import", map[string]string{"filePath": pricesFile, "projectId": project.ID}, &prices)
		var primary, reference domain.InputBinding
		lifecycleRequest(t, desktop, http.MethodPost, "/bind", map[string]string{"workflowId": workflow.ID, "datasetId": orders.ID}, &primary)
		lifecycleRequest(t, desktop, http.MethodPost, "/bind", map[string]string{"workflowId": workflow.ID, "datasetId": prices.ID, "inputId": "prices"}, &reference)
		if primary.Status != domain.BindingStatusReady || reference.Status != domain.BindingStatusReady {
			t.Fatalf("%s: contract aliases did not survive recipe import: %+v / %+v", month.name, primary, reference)
		}
		var started, completed domain.Run
		lifecycleRequest(t, desktop, http.MethodPost, "/workflows/"+workflow.ID+"/run", map[string]any{
			"inputFiles":        map[string]string{"orders": orders.ID, "prices": prices.ID},
			"binding":           primary,
			"referenceBindings": map[string]domain.InputBinding{"prices": reference},
		}, &started)
		waitForServerCondition(t, operationTimeout, func() bool {
			lifecycleRequest(t, desktop, http.MethodGet, "/runs/"+started.ID, nil, &completed)
			return completed.Status != domain.RunStatusRunning && completed.Status != domain.RunStatusPending
		})
		if completed.Status != domain.RunStatusSucceeded || len(completed.Artifacts) != 1 {
			t.Fatalf("%s: desktop run failed: %+v", month.name, completed)
		}
		desktopOut := filepath.Join(dir, month.name+"-desktop.csv")
		lifecycleRequest(t, desktop, http.MethodPost, "/export", map[string]any{"datasetId": completed.Artifacts[0].Meta["datasetId"], "outputPath": desktopOut}, nil)
		cliOut := filepath.Join(dir, month.name+"-headless.csv")
		result, err := headless.RunHeadlessInputs(t.Context(), yaml, map[string]string{"": ordersFile, "prices": pricesFile}, cliOut, HeadlessOptions{})
		if err != nil {
			t.Fatalf("%s: exported recipe failed headlessly: %v", month.name, err)
		}
		if got, want := read(cliOut), read(desktopOut); !bytes.Equal(got, want) || string(want) != month.want {
			t.Fatalf("%s: headless %q, desktop %q, expected %q", month.name, got, want, month.want)
		}
		if month.name == "jan" {
			first = completed
		} else if completed.PreviousRunID != first.ID || len(completed.Drift) == 0 || len(completed.Drift) != len(result.Run.Drift) {
			t.Fatalf("drift or baseline differs: desktop %+v, headless %+v", completed.Drift, result.Run.Drift)
		}
	}

	archive := filepath.Join(dir, "desktop.tar.gz")
	lifecycleRequest(t, desktop, http.MethodPost, "/maintenance/backup", map[string]string{"path": archive}, nil)
	closeDesktop()
	restoredDir := filepath.Join(dir, "restored")
	if err := backup.Restore(archive, restoredDir); err != nil {
		t.Fatal(err)
	}
	restored, _ := lifecycleServer(t, filepath.Join(restoredDir, backup.DatabaseName))
	var history []domain.Run
	lifecycleRequest(t, restored, http.MethodGet, "/workflows/"+workflow.ID+"/runs", nil, &history)
	if len(history) != 2 || history[1].ID != first.ID || history[1].ReferenceInputs["prices"] == nil {
		t.Fatalf("restored history lost the original run or its reference input: %+v", history)
	}
	restoredOut := filepath.Join(dir, "restored-jan.csv")
	lifecycleRequest(t, restored, http.MethodPost, "/export", map[string]any{"datasetId": history[1].Artifacts[0].Meta["datasetId"], "outputPath": restoredOut}, nil)
	if !bytes.Equal(read(restoredOut), read(filepath.Join(dir, "jan-desktop.csv"))) {
		t.Fatal("historical export changed after restore")
	}
}

func TestWorkflowFilesRejectLegacyFormats(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, backup.DatabaseName))
	postRejected := func(endpoint string, body map[string]string) {
		t.Helper()
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		s.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, endpoint, bytes.NewReader(data)))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("POST %s: got %d, want 400: %s", endpoint, rec.Code, rec.Body)
		}
	}
	for name, contents := range map[string]string{
		"legacy.json": `{"id":"old","version":4,"name":"Legacy workflow","steps":[]}`,
		"old.yaml":    "version: workflow.v2\nname: Old\n",
	} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		postRejected("/workflows/import", map[string]string{"filePath": path})
	}
	var workflows []domain.Workflow
	lifecycleRequest(t, s, http.MethodGet, "/workflows", nil, &workflows)
	if len(workflows) != 0 {
		t.Fatalf("unexpected workflows after rejected imports: %+v", workflows)
	}

	var wf domain.Workflow
	lifecycleRequest(t, s, http.MethodPost, "/workflows", map[string]string{"name": "Orders"}, &wf)
	output := filepath.Join(dir, "export.json")
	postRejected("/workflows/"+wf.ID+"/export", map[string]string{"outputPath": output})
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("rejected export wrote an output: %v", err)
	}
}
