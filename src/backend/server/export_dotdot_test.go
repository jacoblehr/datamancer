package server

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"datamancer/src/backend/domain"
)

// The snapshot guard reads ".." in the text, while a write follows a symlink
// first, so link/.. can mean the private folder to the write and an ordinary
// folder to the guard. Every export the user can point at a path refuses it.
func TestExportsRefuseDotDotInTheDestination(t *testing.T) {
	f := newPublishFixture(t)
	snapshot := f.s.store.DatasetSnapshotPath(f.dataset.ID)
	private := filepath.Dir(snapshot)
	before := f.read(snapshot)

	// A findings snapshot for the findings export.
	if err := f.s.duckDB.ExecSQL(t.Context(), `CREATE TABLE dotdot_findings AS SELECT 'missing' category, 'b' AS id`); err != nil {
		t.Fatal(err)
	}
	findingsPath := f.s.store.DatasetSnapshotPath("dotdot-findings")
	if err := f.s.duckDB.SnapshotParquet(t.Context(), "dotdot_findings", findingsPath); err != nil {
		t.Fatal(err)
	}
	columns, err := f.s.duckDB.DescribeTable(t.Context(), "dotdot_findings")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.persistDataset(&domain.Dataset{ID: "dotdot-findings", Name: "findings", SnapshotPath: findingsPath, Columns: columns, CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.store.SaveRun(&domain.Run{ID: "run-dotdot", WorkflowID: f.wf.ID, Status: domain.RunStatusSucceeded, StartedAt: time.Now(), CompareSummaries: map[string]domain.CompareSummary{"compare": {StepID: "compare", FindingsDataset: "dotdot-findings"}}}); err != nil {
		t.Fatal(err)
	}
	const findingsRoute = "/runs/run-dotdot/compare/compare/export"

	// Lexically link/../datasets is under outer; followed, it is the private folder.
	outer := filepath.Join(f.dir, "outer")
	if err := os.MkdirAll(filepath.Join(outer, "datasets"), 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(outer, "link")
	if err := os.Symlink(private, link); err != nil {
		t.Skip("symlinks are not available:", err)
	}
	sep := string(os.PathSeparator)
	through := func(name string) string { return link + sep + ".." + sep + "datasets" + sep + name }
	name := filepath.Base(snapshot)

	for _, tc := range []struct {
		label, route, written string
		body                  map[string]any
	}{
		{"export over a snapshot", "/export", snapshot,
			map[string]any{"datasetId": f.dataset.ID, "outputPath": through(name)}},
		{"export a new file", "/export", filepath.Join(private, "planted.csv"),
			map[string]any{"datasetId": f.dataset.ID, "outputPath": through("planted.csv")}},
		{"export a parquet target", "/export", snapshot,
			map[string]any{"datasetId": f.dataset.ID, "target": map[string]any{"type": "parquet", "filePath": through(name)}}},
		{"export a SQLite file path", "/export", filepath.Join(private, "planted.db"),
			map[string]any{"datasetId": f.dataset.ID, "target": map[string]any{"type": "sqlite", "table": "t", "filePath": through("planted.db")}}},
		{"export a SQLite DSN", "/export", filepath.Join(private, "planted-dsn.db"),
			map[string]any{"datasetId": f.dataset.ID, "target": map[string]any{"type": "sqlite", "table": "t", "dsn": through("planted-dsn.db")}}},
		{"findings export", findingsRoute, filepath.Join(private, "findings.csv"),
			map[string]any{"outputPath": through("findings.csv")}},
	} {
		code, body := call(t, f.s, http.MethodPost, tc.route, tc.body)
		if code != http.StatusBadRequest || !strings.Contains(string(body), "cannot contain") {
			t.Errorf("%s: %d %s", tc.label, code, body)
		}
		if tc.written != snapshot {
			if _, err := os.Lstat(tc.written); err == nil {
				t.Errorf("%s: wrote %s inside the private folder", tc.label, filepath.Base(tc.written))
				os.Remove(tc.written)
			}
		} else if f.read(snapshot) != before {
			t.Errorf("%s: overwrote the snapshot", tc.label)
			f.write(snapshot, before)
		}
	}

	// Two dots inside a name are not a path component, and the path is kept as given.
	for route, body := range map[string]map[string]any{
		"/export":     {"datasetId": f.dataset.ID},
		findingsRoute: {},
	} {
		normal := filepath.Join(outer, "report..v2.csv")
		body["outputPath"] = normal
		code, response := call(t, f.s, http.MethodPost, route, body)
		if code != http.StatusOK || !strings.Contains(string(response), "report..v2.csv") {
			t.Fatalf("%s normal path: %d %s", route, code, response)
		}
		if f.read(normal) == "" {
			t.Fatalf("%s: normal path was not written", route)
		}
		if err := os.Remove(normal); err != nil {
			t.Fatal(err)
		}
	}
}
