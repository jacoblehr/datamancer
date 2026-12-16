package server

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"datamancer/src/backend/domain"
)

// A workflow joins its monthly orders with a monthly price list: both are run
// inputs with their own captured contract, and each run uses its own files.
func TestRunWithReferenceInput(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	wf := &domain.Workflow{ID: "orders", Steps: []domain.WorkflowStep{{
		ID: "price", Type: domain.StepTypeTransform, Enabled: true,
		Config: domain.StepConfig{"op": "join", "params": map[string]any{"input": "prices", "on": []any{"sku"}, "how": "left"}},
	}}}
	if err := s.store.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	run := func(orders, prices string, approval *domain.InputBinding) domain.Run {
		t.Helper()
		files := map[string]string{"main": orders}
		if prices != "" {
			files["prices"] = prices
		}
		body := map[string]any{"inputFiles": files}
		if approval != nil {
			body["referenceBindings"] = map[string]*domain.InputBinding{"prices": approval}
		}
		var started domain.Run
		lifecycleRequest(t, s, "POST", "/workflows/"+wf.ID+"/run", body, &started)
		var finished domain.Run
		waitForServerCondition(t, 10e9, func() bool {
			lifecycleRequest(t, s, "GET", "/runs/"+started.ID, nil, &finished)
			return finished.Status == domain.RunStatusSucceeded || finished.Status == domain.RunStatusFailed
		})
		return finished
	}
	price := func(r domain.Run) string {
		t.Helper()
		if r.Status != domain.RunStatusSucceeded {
			t.Fatalf("run failed: %s", r.Error)
		}
		page := lifecycleRows(t, s, r.Artifacts[0].Meta["datasetId"].(string))
		var parts []string
		for _, row := range page.Rows {
			parts = append(parts, row["sku"].(string)+"="+strings.TrimSpace(toText(row["price"])))
		}
		return strings.Join(parts, ",")
	}
	ordersJan := replayImport(t, s, dir, "orders-jan.csv", "sku,qty\nA,1\nB,2\n")
	pricesJan := replayImport(t, s, dir, "prices-jan.csv", "sku,price\nA,10\nB,20\n")
	first := run(ordersJan.ID, pricesJan.ID, nil)
	if got := price(first); got != "A=10,B=20" {
		t.Fatalf("January: %s", got)
	}
	stored, _ := s.store.GetWorkflow(wf.ID)
	if len(stored.InputContracts) != 2 {
		t.Fatalf("both contracts should be captured: %+v", stored.InputContracts)
	}
	if r := run(ordersJan.ID, "", nil); r.Status != domain.RunStatusFailed || !strings.Contains(r.Error, `"prices"`) {
		t.Fatalf("missing reference input: %+v", r)
	}
	// February reuses the primary dataset but needs review for the renamed
	// lookup key. The reference's row-count drift must be reported by name.
	pricesFeb := replayImport(t, s, dir, "prices-feb.csv", "code,price\nA,11\nC,30\nD,40\nE,50\n")
	if r := run(ordersJan.ID, pricesFeb.ID, nil); r.Status != domain.RunStatusFailed || !strings.Contains(r.Error, "binding") {
		t.Fatalf("reference input must bind or have its own approval: %+v", r)
	}
	var binding domain.InputBinding
	request := map[string]any{"workflowId": wf.ID, "inputId": "prices", "datasetId": pricesFeb.ID}
	lifecycleRequest(t, s, "POST", "/bind", request, &binding)
	if binding.Status == domain.BindingStatusReady || binding.ContractID != "prices" {
		t.Fatalf("preflight should require reference review: %+v", binding)
	}
	request["columnMappings"] = []domain.ColumnMapping{{ExpectedName: "sku", ActualName: "code"}, {ExpectedName: "price", ActualName: "price"}}
	lifecycleRequest(t, s, "POST", "/bind", request, &binding)
	if binding.Status != domain.BindingStatusReady {
		t.Fatalf("manual review was not accepted: %+v", binding)
	}
	stale := binding
	stale.DatasetID = pricesJan.ID
	if r := run(ordersJan.ID, pricesFeb.ID, &stale); r.Status != domain.RunStatusFailed || !strings.Contains(r.Error, "different dataset or input contract") {
		t.Fatalf("stale reference approval should fail: %+v", r)
	}
	second := run(ordersJan.ID, pricesFeb.ID, &binding)
	if got := price(second); got != "A=11,B=<nil>" {
		t.Fatalf("February uses its reviewed price list: %s", got)
	}
	ref := second.ReferenceInputs["prices"]
	if second.PreviousRunID != first.ID || ref == nil || !ref.Compared || ref.Stats == nil || ref.Stats.Rows != 4 || ref.Binding.DatasetID != pricesFeb.ID || ref.DatasetID == "" {
		t.Fatalf("reference provenance not recorded: %+v / %+v", second, ref)
	}
	if len(second.Drift) == 0 {
		t.Fatal("reference drift not detected")
	}
	for _, warning := range second.Drift {
		if warning.InputID != "prices" {
			t.Fatalf("unexpected drift on unchanged primary input: %+v", warning)
		}
	}
}

// toText prints a numeric price without a trailing ".0".
func toText(v any) string {
	if v == nil {
		return "<nil>"
	}
	return strings.TrimSuffix(fmt.Sprint(v), ".0")
}
