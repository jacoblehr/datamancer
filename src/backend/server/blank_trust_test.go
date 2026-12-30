package server

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"slices"
	"testing"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/duckdb"
)

// A spaces-only ID trims to empty text. The saved not_null check counts it as
// filled and publishes it, as it did before; the output's profile must still
// call it blank and list its row, and the nonblank check must reject it.
func TestBlankIDIsReportedWhileNotNullStillPasses(t *testing.T) {
	f := newPublishFixture(t)
	path := filepath.Join(f.dir, "blank.csv")
	f.write(path, "customer_id,name\n00123,Ada\n   ,Barbara\n")
	ds := f.importFile(path)
	wf := f.workflow("ids")
	f.addStep(wf.ID, map[string]any{"op": "trim", "column": "customer_id"})
	f.addStep(wf.ID, map[string]any{"op": "assert", "params": map[string]any{"check": "not_null", "column": "customer_id"}})
	run := f.run(wf.ID, map[string]string{"main": ds.ID})
	out := filepath.Join(f.dir, "out.csv")
	if code, _ := f.publish(wf.ID, run.ID, out, false); run.Status != domain.RunStatusSucceeded || code != http.StatusOK {
		t.Fatalf("not_null behaviour changed: run %s, publish %d", run.Status, code)
	}

	for _, id := range []string{ds.ID, run.OutputDatasetID} {
		var p domain.Profile
		lifecycleRequest(t, f.s, http.MethodPost, "/profile/"+id, nil, &p)
		column := p.ColumnProfiles[0]
		if column.BlankCount != 1 || column.BlankRate != 0.5 {
			t.Fatalf("customer_id blank = %d (%v), want 1", column.BlankCount, column.BlankRate)
		}
		i := slices.IndexFunc(p.Issues, func(issue domain.Issue) bool { return issue.Type == domain.IssueTypeBlankValues })
		if i < 0 || p.Issues[i].Column != "customer_id" || p.Issues[i].AffectedRows != 1 {
			t.Fatalf("blank observation: %+v", p.Issues)
		}
		var page duckdb.AffectedRowsPage
		rec := affectedRowsPost(t, f.s, id, `{"kind":"blank_values","column":"customer_id"}`)
		if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || page.Total != 1 || page.Rows[0]["name"] != "Barbara" {
			t.Fatalf("blank rows: %v %s", err, rec.Body.String())
		}
	}

	f.addStep(wf.ID, map[string]any{"op": "assert", "params": map[string]any{"check": "nonblank", "column": "customer_id"}})
	if run := f.run(wf.ID, map[string]string{"main": ds.ID}); run.Status != domain.RunStatusFailed {
		t.Fatalf("nonblank passed a blank ID: %s", run.Status)
	}
}
