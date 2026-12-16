package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"datamancer/src/backend/domain"
)

func monthCSV(rows int, statuses []string, amount func(i int) string) string {
	var b strings.Builder
	b.WriteString("id,status,amount\n")
	for i := 0; i < rows; i++ {
		fmt.Fprintf(&b, "%d,%s,%s\n", i, statuses[i%len(statuses)], amount(i))
	}
	return b.String()
}

func TestSecondRunReportsDrift(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	wf := &domain.Workflow{ID: "monthly", Steps: []domain.WorkflowStep{{ID: "trim", Type: domain.StepTypeTransform, Enabled: true, Config: domain.StepConfig{"column": "status", "op": "trim"}}}}
	if err := s.store.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	month1 := replayImport(t, s, dir, "m1.csv", monthCSV(100, []string{"active", "inactive"}, func(i int) string { return fmt.Sprint(10 + i%5) }))
	first := replayRun(t, s, wf.ID, "main", month1.ID, nil)
	if first.Status != domain.RunStatusSucceeded || first.InputStats == nil || first.InputStats.Rows != 100 || len(first.Drift) != 0 || first.PreviousRunID != "" {
		t.Fatalf("first run: %+v", first)
	}
	month2 := replayImport(t, s, dir, "m2.csv", monthCSV(300, []string{"active", "inactive", "suspended"}, func(i int) string {
		if i%2 == 0 {
			return ""
		}
		return fmt.Sprint(500 + i%5)
	}))
	second := replayRun(t, s, wf.ID, "main", month2.ID, nil)
	if second.Status != domain.RunStatusSucceeded || second.PreviousRunID != first.ID {
		t.Fatalf("second run: %+v", second)
	}
	got := map[string]bool{}
	for _, w := range second.Drift {
		got[w.Column+"/"+string(w.Kind)] = true
	}
	for _, want := range []string{"/row_count_change", "status/new_enum_values", "amount/null_rate_change", "amount/distribution_change"} {
		if !got[want] {
			t.Errorf("missing drift %s in %+v", want, second.Drift)
		}
	}
	stored, err := s.store.GetRun(second.ID)
	if err != nil || len(stored.Drift) != len(second.Drift) || stored.InputDatasetID == "" {
		t.Fatalf("drift not persisted: %+v, %v", stored, err)
	}
}

func TestContractSchemaEditsAreValidatedAndUsedByBinding(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	wf := &domain.Workflow{ID: "contract", Steps: []domain.WorkflowStep{{ID: "trim", Type: domain.StepTypeTransform, Enabled: true, Config: domain.StepConfig{"column": "status", "op": "trim"}}}}
	if err := s.store.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	first := replayImport(t, s, dir, "m1.csv", "id,status\n1,a\n")
	if run := replayRun(t, s, wf.ID, "main", first.ID, nil); run.Status != domain.RunStatusSucceeded {
		t.Fatalf("baseline run: %+v", run)
	}
	schema := []domain.ColumnContract{
		{Name: "id", Type: domain.ColumnTypeInteger, Required: true},
		{Name: "status", Type: domain.ColumnTypeString, Required: true, Aliases: []string{"state"}},
	}
	var updated domain.Workflow
	lifecycleRequest(t, s, http.MethodPut, "/workflows/"+wf.ID+"/contracts/main/schema", map[string]any{"schema": schema}, &updated)
	if len(updated.InputContracts) != 1 || updated.InputContracts[0].Schema[1].Aliases[0] != "state" {
		t.Fatalf("schema not saved: %+v", updated.InputContracts)
	}
	// The alias binds a renamed column automatically on the next run.
	renamed := replayImport(t, s, dir, "m2.csv", "id,state\n2,b\n")
	if run := replayRun(t, s, wf.ID, "main", renamed.ID, nil); run.Status != domain.RunStatusSucceeded {
		t.Fatalf("alias-bound run: %+v", run)
	}
	bad := []domain.ColumnContract{{Name: "id"}, {Name: "ID"}}
	body, _ := json.Marshal(map[string]any{"schema": bad})
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/workflows/"+wf.ID+"/contracts/main/schema", bytes.NewReader(body)))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid schema status %d: %s", rec.Code, rec.Body.String())
	}
}
