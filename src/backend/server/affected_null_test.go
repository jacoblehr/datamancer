package server

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"

	"datamancer/src/backend/duckdb"
)

// Method: the lifecycle CSV has no nulls, so the blank kind returns an empty
// page when a column is given, and must reject a request without one.
func TestAffectedRowsHandlerBlankKindNeedsColumn(t *testing.T) {
	dir := t.TempDir()
	s, closeServer := lifecycleServer(t, filepath.Join(dir, "datamancer.db"))
	defer closeServer()
	ds := importLifecycleCSV(t, s, dir)

	if rec := affectedRowsPost(t, s, ds.ID, `{"kind":"blank_values"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("blank kind without column: status %d, want 400: %s", rec.Code, rec.Body.String())
	}
	rec := affectedRowsPost(t, s, ds.ID, `{"kind":"blank_values","column":"email"}`)
	var page duckdb.AffectedRowsPage
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if page.Total != 0 || len(page.Rows) != 0 {
		t.Fatalf("blank page on a blank-free column: %+v", page)
	}
}
