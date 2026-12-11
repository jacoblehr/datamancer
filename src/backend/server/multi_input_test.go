package server

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"refinery/src/backend/domain"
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
	run := func(orders, prices string) domain.Run {
		t.Helper()
		files := map[string]string{"main": orders}
		if prices != "" {
			files["prices"] = prices
		}
		var started domain.Run
		lifecycleRequest(t, s, "POST", "/workflows/"+wf.ID+"/run", map[string]any{"inputFiles": files}, &started)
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
	if got := price(run(ordersJan.ID, pricesJan.ID)); got != "A=10,B=20" {
		t.Fatalf("January: %s", got)
	}
	stored, _ := s.store.GetWorkflow(wf.ID)
	if len(stored.InputContracts) != 2 {
		t.Fatalf("both contracts should be captured: %+v", stored.InputContracts)
	}
	pricesFeb := replayImport(t, s, dir, "prices-feb.csv", "sku,price\nA,11\nC,30\n")
	if got := price(run(ordersJan.ID, pricesFeb.ID)); got != "A=11,B=<nil>" {
		t.Fatalf("February uses its own price list: %s", got)
	}
	if r := run(ordersJan.ID, ""); r.Status != domain.RunStatusFailed || !strings.Contains(r.Error, `"prices"`) {
		t.Fatalf("missing reference input: %+v", r)
	}
	renamed := replayImport(t, s, dir, "prices-mar.csv", "code,price\nA,12\n")
	if r := run(ordersJan.ID, renamed.ID); r.Status != domain.RunStatusFailed || !strings.Contains(r.Error, "binding") {
		t.Fatalf("reference input must bind automatically: %+v", r)
	}
}

// toText prints a numeric price without a trailing ".0".
func toText(v any) string {
	if v == nil {
		return "<nil>"
	}
	return strings.TrimSuffix(fmt.Sprint(v), ".0")
}
