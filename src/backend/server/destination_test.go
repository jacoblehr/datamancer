package server

import (
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"datamancer/src/backend/domain"
)

// guardFixture keeps the data folder apart from the folder a user exports to,
// with a passing run to publish, findings to export and a report to write.
type guardFixture struct {
	*publishFixture
	run     domain.Run
	out     string // an ordinary folder
	private string // the data folder
}

func newGuardFixture(t *testing.T) *guardFixture {
	t.Helper()
	f := &guardFixture{publishFixture: newPublishFixture(t), out: t.TempDir()}
	f.private = f.s.store.Dir()
	f.run = f.publishFixture.run(f.wf.ID, map[string]string{"main": f.dataset.ID})
	if err := f.s.duckDB.ExecSQL(t.Context(), `CREATE TABLE guard_findings AS SELECT 'missing' category, 'b' AS id`); err != nil {
		t.Fatal(err)
	}
	path := f.s.store.DatasetSnapshotPath("guard-findings")
	if err := f.s.duckDB.SnapshotParquet(t.Context(), "guard_findings", path); err != nil {
		t.Fatal(err)
	}
	columns, err := f.s.duckDB.DescribeTable(t.Context(), "guard_findings")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.persistDataset(&domain.Dataset{ID: "guard-findings", Name: "findings", SnapshotPath: path, Columns: columns, CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.store.SaveRun(&domain.Run{ID: "run-guard", WorkflowID: f.wf.ID, Status: domain.RunStatusSucceeded, StartedAt: time.Now().Add(-time.Hour), CompareSummaries: map[string]domain.CompareSummary{"compare": {StepID: "compare", FindingsDataset: "guard-findings"}}}); err != nil {
		t.Fatal(err)
	}
	return f
}

// guardRoute writes to a user-chosen path; ext is what the route insists on.
type guardRoute struct {
	name, ext, route string
	body             func(path string) any
}

func (f *guardFixture) routes() []guardRoute {
	export := func(kind string, set func(target map[string]any, path string)) func(string) any {
		return func(path string) any {
			target := map[string]any{"type": kind, "table": "datasets"}
			set(target, path)
			return map[string]any{"datasetId": f.dataset.ID, "target": target}
		}
	}
	filePath := func(target map[string]any, path string) { target["filePath"] = path }
	findings := func(path string) any { return map[string]any{"outputPath": path} }
	publish := func(path string) any {
		return publishRequest{RunID: f.run.ID, OutputPath: path, Replace: true}
	}
	report := func(readiness bool) func(string) any {
		return func(path string) any { return map[string]any{"outputPath": path, "readiness": readiness} }
	}
	publishRoute := "/workflows/" + f.wf.ID + "/publish"
	findingsRoute := "/runs/run-guard/compare/compare/export"
	return []guardRoute{
		{"export csv", ".csv", "/export", export("file", filePath)},
		{"export xlsx", ".xlsx", "/export", export("file", filePath)},
		{"export parquet", ".parquet", "/export", export("file", filePath)},
		{"export parquet type", "", "/export", export("parquet", filePath)},
		{"export sqlite filePath", "", "/export", export("sqlite", filePath)},
		{"export sqlite dsn", "", "/export", export("sqlite", func(target map[string]any, path string) { target["dsn"] = path })},
		{"export sqlite dsn with options", "", "/export", export("sqlite", func(target map[string]any, path string) {
			target["dsn"] = path + "?_pragma=busy_timeout(1000)"
		})},
		{"export sqlite file URI", "", "/export", export("sqlite", func(target map[string]any, path string) {
			target["dsn"] = "file:" + (&url.URL{Path: filepath.ToSlash(path)}).EscapedPath()
		})},
		{"export sqlite escaped URI", "", "/export", export("sqlite", func(target map[string]any, path string) {
			escaped := (&url.URL{Path: filepath.ToSlash(path)}).EscapedPath()
			target["dsn"] = "file:" + strings.ReplaceAll(escaped, ".", "%2E") + "?mode=rwc"
		})},
		{"findings csv", ".csv", findingsRoute, findings},
		{"findings json", ".json", findingsRoute, findings},
		{"findings ndjson", ".ndjson", findingsRoute, findings},
		{"publish csv", ".csv", publishRoute, publish},
		{"publish xlsx", ".xlsx", publishRoute, publish},
		{"publish parquet", ".parquet", publishRoute, publish},
		{"run report", ".html", "/runs/run-guard/report", report(false)},
		{"readiness report", ".html", "/runs/run-guard/report", report(true)},
		{"backup", "", "/maintenance/backup", func(path string) any { return map[string]any{"path": path} }},
	}
}

func (f *guardFixture) refused(route guardRoute, label, path string) {
	f.t.Helper()
	code, body := call(f.t, f.s, http.MethodPost, route.route, route.body(path))
	if code != http.StatusBadRequest || !strings.Contains(string(body), "private data folder") {
		f.t.Errorf("%s to %s: %d %.200s", route.name, label, code, body)
	}
}

// intact fails unless the app database and the input snapshot still work.
func (f *guardFixture) intact(snapshot string) {
	f.t.Helper()
	var columns string
	if err := f.s.store.DB().QueryRow(`SELECT group_concat(name) FROM pragma_table_info('datasets')`).Scan(&columns); err != nil {
		f.t.Fatal(err)
	}
	if !strings.Contains(columns, "project_id") {
		f.t.Fatalf("the app's datasets table was replaced: %s", columns)
	}
	if f.read(f.s.store.DatasetSnapshotPath(f.dataset.ID)) != snapshot {
		f.t.Fatal("the snapshot changed")
	}
}

func TestEveryDestinationRefusesTheDataFolder(t *testing.T) {
	f := newGuardFixture(t)
	db := f.s.store.DBPath()
	snapshot := f.s.store.DatasetSnapshotPath(f.dataset.ID)
	before := f.read(snapshot)

	for _, route := range f.routes() {
		ext := route.ext
		check := func(label, path string) {
			t.Helper()
			f.refused(route, label, path)
			f.intact(before)
		}
		// New files, at the top and deeper.
		check("a new file in the data folder", filepath.Join(f.private, "new"+ext))
		check("a new file among the snapshots", filepath.Join(f.private, "datasets", "new"+ext))
		// The same places and files under other names.
		for label, make := range map[string]func(name string) (string, error){
			"a symlink to the database":         func(name string) (string, error) { return name, os.Symlink(db, name) },
			"a hard link to the database":       func(name string) (string, error) { return name, os.Link(db, name) },
			"a hard link to the WAL":            func(name string) (string, error) { return name, os.Link(db+"-wal", name) },
			"a hard link to a snapshot":         func(name string) (string, error) { return name, os.Link(snapshot, name) },
			"a dangling symlink to the journal": func(name string) (string, error) { return name, os.Symlink(db+"-journal", name) },
		} {
			name, err := make(filepath.Join(f.out, strings.ReplaceAll(route.name+label, " ", "-")+ext))
			if err != nil && strings.Contains(label, "symlink") && runtime.GOOS == "windows" {
				continue
			}
			if err != nil {
				t.Fatalf("%s: %v", label, err)
			}
			check(label, name)
		}
		linked := filepath.Join(f.out, strings.ReplaceAll(route.name, " ", "-")+"-folder")
		if err := os.Symlink(f.private, linked); err == nil {
			check("a symlinked data folder", filepath.Join(linked, "new"+ext))
		} else if runtime.GOOS != "windows" {
			t.Fatal(err)
		}
		// Only case-insensitive volumes make this the same folder.
		upper := filepath.Join(filepath.Dir(f.private), strings.ToUpper(filepath.Base(f.private)))
		if info, err := os.Stat(upper); err == nil {
			if real, _ := os.Stat(f.private); os.SameFile(info, real) {
				check("the data folder in other letter case", filepath.Join(upper, "new"+ext))
			}
		}
	}
	// The database and side files by their own names, where the format allows.
	for _, route := range f.routes() {
		if route.ext != "" {
			continue
		}
		for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
			f.refused(route, "the database"+suffix, db+suffix)
			f.intact(before)
		}
	}
}

// Headless runs and watched folders write without the HTTP handlers.
func TestExportsWithoutAHandlerRefuseTheDataFolder(t *testing.T) {
	f := newGuardFixture(t)
	db := f.s.store.DBPath()
	before := f.read(f.s.store.DatasetSnapshotPath(f.dataset.ID))
	for _, target := range []domain.DatasetSource{
		{Type: domain.DatasetSourceFile, FilePath: filepath.Join(f.private, "out.csv")},
		{Type: domain.DatasetSourceSQLite, Table: "datasets", FilePath: db},
	} {
		if err := f.s.exportDataset(t.Context(), f.run.OutputDatasetID, target); !errors.Is(err, errDestinationPrivate) {
			t.Errorf("headless to %s: %v", filepath.Base(target.FilePath), err)
		}
		if err := f.s.exportSnapshot(t.Context(), f.run.OutputDatasetID, target, true, nil); !errors.Is(err, errDestinationPrivate) {
			t.Errorf("watched folder to %s: %v", filepath.Base(target.FilePath), err)
		}
		f.intact(before)
	}
}

// A database reached through a link out of the data folder is still private.
func TestDestinationRefusesADatabaseLinkedElsewhere(t *testing.T) {
	dir := t.TempDir()
	private, elsewhere := filepath.Join(dir, "data"), filepath.Join(dir, "elsewhere")
	for _, d := range []string{private, elsewhere} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	real := filepath.Join(elsewhere, "real.db")
	if err := os.WriteFile(real, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, filepath.Join(private, "metadata.db")); err != nil {
		t.Skip("symlinks are not available:", err)
	}
	s, _ := lifecycleServer(t, filepath.Join(private, "metadata.db"))
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		if err := s.checkDestination(real + suffix); err == nil {
			t.Errorf("allowed %s", filepath.Base(real+suffix))
		}
	}
	if err := s.checkDestination(filepath.Join(elsewhere, "out.csv")); err != nil {
		t.Errorf("refused an ordinary neighbour: %v", err)
	}
}

// Options in a SQLite DSN run as SQL, so one could ATTACH the app database from
// an ordinary target.
func TestExportRefusesSQLInASQLiteDSN(t *testing.T) {
	f := newGuardFixture(t)
	before := f.read(f.s.store.DatasetSnapshotPath(f.dataset.ID))
	attack := "cache_size=1; ATTACH DATABASE '" + f.s.store.DBPath() + "' AS app; DROP TABLE app.datasets"
	for _, prefix := range []string{"", "file:"} {
		dsn := prefix + filepath.Join(f.out, "ordinary.db") + "?" + url.Values{"_pragma": {attack}}.Encode()
		code, body := call(t, f.s, http.MethodPost, "/export", map[string]any{"datasetId": f.dataset.ID, "target": map[string]any{"type": "sqlite", "table": "t", "dsn": dsn}})
		if code != http.StatusBadRequest {
			t.Errorf("%q: %d %.200s", prefix, code, body)
		}
		f.intact(before)
	}
}
