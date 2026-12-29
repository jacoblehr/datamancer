package server

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"datamancer/src/backend/domain"
)

// Each case had the guard check one string while the write used another.

// filePath reaches the SQLite driver when dsn is empty, and must be a plain path
// there: not options, which run as SQL, and not a URI.
func TestExportTreatsASQLiteFilePathAsAPath(t *testing.T) {
	f := newGuardFixture(t)
	db := f.s.store.DBPath()
	before := f.read(f.s.store.DatasetSnapshotPath(f.dataset.ID))
	options := "?" + url.Values{"_pragma": {"cache_size=1; ATTACH DATABASE '" + db + "' AS app; DROP TABLE app.datasets"}}.Encode()
	single := "?_pragma=" + url.QueryEscape("cache_size=1")
	ordinary := filepath.Join(f.out, "ordinary.db")
	for label, filePath := range map[string]string{
		"several statements":    ordinary + options,
		"several, as a URI":     "file:" + ordinary + options,
		"one statement":         ordinary + single,
		"a URI without options": "file:" + ordinary,
	} {
		code, body := call(t, f.s, http.MethodPost, "/export", map[string]any{"datasetId": f.dataset.ID, "target": map[string]any{"type": "sqlite", "table": "t", "filePath": filePath}})
		if code != http.StatusBadRequest {
			t.Errorf("%s: %d %.200s", label, code, body)
		}
		// Headless --target-file has no handler in front of it.
		target := domain.DatasetSource{Type: domain.DatasetSourceSQLite, Table: "t", FilePath: filePath}
		if err := f.s.exportDataset(context.Background(), f.dataset.ID, target); err == nil {
			t.Errorf("%s: headless export was allowed", label)
		}
		f.intact(before)
	}
}

// dotDotTrap is a path that reads as `private` in its text and reaches an
// ordinary folder when a symlink is followed before "..".
func dotDotTrap(t *testing.T, f *guardFixture, name string) string {
	t.Helper()
	sub := filepath.Join(f.out, "sub")
	// The ordinary folder has the same layout, so the path resolves.
	for _, dir := range []string{sub, filepath.Join(f.out, filepath.Base(f.private))} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(filepath.Dir(f.private), "trap")
	if err := os.Symlink(sub, link); err != nil && !os.IsExist(err) {
		t.Skip("symlinks are not available:", err)
	}
	sep := string(os.PathSeparator)
	return link + sep + ".." + sep + filepath.Base(f.private) + sep + name
}

func TestBackupRefusesDotDot(t *testing.T) {
	f := newGuardFixture(t)
	before := f.read(f.s.store.DatasetSnapshotPath(f.dataset.ID))
	for _, name := range []string{filepath.Base(f.s.store.DBPath()), "planted.tar.gz"} {
		code, body := call(t, f.s, http.MethodPost, "/maintenance/backup", map[string]any{"path": dotDotTrap(t, f, name)})
		if code != http.StatusBadRequest || !strings.Contains(string(body), "cannot contain") {
			t.Errorf("%s: %d %.200s", name, code, body)
		}
	}
	if _, err := os.Lstat(filepath.Join(f.private, "planted.tar.gz")); err == nil {
		t.Error("a backup was written into the data folder")
	}
	f.intact(before)
}

// Writers make their temporary file in the path's text folder, so that folder
// must be allowed too.
func TestDestinationRefusesATemporaryFileInTheDataFolder(t *testing.T) {
	f := newGuardFixture(t)
	path := dotDotTrap(t, f, "report.html")
	if err := f.s.checkDestination(path); err == nil {
		t.Error("allowed a path whose temporary file lands in the data folder")
	}
	code, body := call(t, f.s, http.MethodPost, "/runs/run-guard/report", map[string]any{"outputPath": path})
	if code != http.StatusBadRequest {
		t.Errorf("report: %d %.200s", code, body)
	}
}

// A refused headless run must not have made folders first.
func TestHeadlessMakesNoFolderInTheDataFolder(t *testing.T) {
	f := newGuardFixture(t)
	made := filepath.Join(f.private, "made-for-output")
	_, err := f.s.RunHeadlessInputs(context.Background(), "version: workflow.v1\nname: n\ninputs:\n  - id: main\nsteps: []\n",
		map[string]string{"": f.input}, filepath.Join(made, "out.csv"), HeadlessOptions{})
	if err == nil {
		t.Error("allowed")
	}
	if _, err := os.Lstat(made); err == nil {
		t.Error("made a folder in the data folder")
	}
}
