package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"datamancer/src/backend/duckdb"
)

// Method: a three-row CSV where every name has padding, so the whitespace kind
// flags all rows. Each case posts one body to the real mux and checks the status
// and, for successful pages, the total and the bounded row count.
func affectedRowsPost(t *testing.T, s *Server, id, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/datasets/"+id+"/affected-rows", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, req)
	return rec
}

func TestAffectedRowsHandlerPagesAndBoundsWhitespaceRows(t *testing.T) {
	dir := t.TempDir()
	s, closeServer := lifecycleServer(t, filepath.Join(dir, "datamancer.db"))
	defer closeServer()
	ds := importLifecycleCSV(t, s, dir)

	var all duckdb.AffectedRowsPage
	rec := affectedRowsPost(t, s, ds.ID, `{"kind":"leading_trailing_whitespace","column":"name"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &all); err != nil {
		t.Fatal(err)
	}
	if all.Total != 3 || len(all.Rows) != 3 || all.Rows[0]["name"] != " Alice " {
		t.Fatalf("whitespace page: %+v", all)
	}

	// A limit of 1 returns one row and still reports the full total.
	var one duckdb.AffectedRowsPage
	rec = affectedRowsPost(t, s, ds.ID, `{"kind":"leading_trailing_whitespace","column":"name","offset":1,"limit":1}`)
	if err := json.Unmarshal(rec.Body.Bytes(), &one); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if one.Total != 3 || len(one.Rows) != 1 || one.RowIndexes[0] != 1 {
		t.Fatalf("limited page: %+v", one)
	}

	// An oversized or zero limit is clamped to the page maximum, not rejected.
	for _, limit := range []string{`"limit":0`, `"limit":5000`} {
		var clamped duckdb.AffectedRowsPage
		rec = affectedRowsPost(t, s, ds.ID, `{"kind":"leading_trailing_whitespace","column":"name",`+limit+`}`)
		if err := json.Unmarshal(rec.Body.Bytes(), &clamped); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d: %s", limit, rec.Code, rec.Body.String())
		}
		if len(clamped.Rows) != 3 {
			t.Fatalf("%s: rows %d, want 3", limit, len(clamped.Rows))
		}
	}
}

func TestAffectedRowsHandlerRejectsBadInput(t *testing.T) {
	dir := t.TempDir()
	s, closeServer := lifecycleServer(t, filepath.Join(dir, "datamancer.db"))
	defer closeServer()
	ds := importLifecycleCSV(t, s, dir)

	cases := map[string]string{
		"malformed json":       `{"kind":`,
		"unknown kind":         `{"kind":"blank","column":"name"}`,
		"whitespace no column": `{"kind":"leading_trailing_whitespace"}`,
		"unknown column":       `{"kind":"leading_trailing_whitespace","column":"nope"}`,
		"negative offset":      `{"kind":"duplicate_rows","offset":-1}`,
		"negative limit":       `{"kind":"duplicate_rows","limit":-5}`,
	}
	for name, body := range cases {
		rec := affectedRowsPost(t, s, ds.ID, body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400: %s", name, rec.Code, rec.Body.String())
		}
	}
}

func TestAffectedRowsHandlerMissingDatasetAndEmptyDuplicates(t *testing.T) {
	dir := t.TempDir()
	s, closeServer := lifecycleServer(t, filepath.Join(dir, "datamancer.db"))
	defer closeServer()
	ds := importLifecycleCSV(t, s, dir)

	rec := affectedRowsPost(t, s, "no-such-dataset", `{"kind":"duplicate_rows"}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing dataset: status %d, want 404: %s", rec.Code, rec.Body.String())
	}

	// The fixture has no identical rows, so the duplicate view is an empty page, not an error.
	var none duckdb.AffectedRowsPage
	rec = affectedRowsPost(t, s, ds.ID, `{"kind":"duplicate_rows"}`)
	if err := json.Unmarshal(rec.Body.Bytes(), &none); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if none.Total != 0 || len(none.Rows) != 0 {
		t.Fatalf("duplicate page on unique rows: %+v", none)
	}
}
