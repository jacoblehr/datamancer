package server

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"datamancer/src/backend/backup"
	"datamancer/src/backend/domain"
)

func TestGarbageCollectionKeepsHistoryAndRecentCache(t *testing.T) {
	dir := t.TempDir()
	s, closeServer := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	wf := &domain.Workflow{ID: "gc", Steps: []domain.WorkflowStep{
		{ID: "trim", Position: 0, Type: domain.StepTypeTransform, Enabled: true, Config: domain.StepConfig{"column": "name", "op": "trim"}},
		{ID: "upper", Position: 1, Type: domain.StepTypeTransform, Enabled: true, Config: domain.StepConfig{"column": "name", "op": "uppercase"}},
	}}
	if err := s.store.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	var runs []domain.Run
	var imports []domain.Dataset
	for i, body := range []string{"name\n a \n", "name\n b \n", "name\n c \n"} {
		ds := replayImport(t, s, dir, "m"+string(rune('1'+i))+".csv", body)
		imports = append(imports, ds)
		runs = append(runs, replayRun(t, s, wf.ID, "main", ds.ID, nil))
	}
	exists := func(id string) bool {
		_, err := s.store.GetDataset(id)
		return err == nil
	}
	// Orphans are only reclaimed once the database is no longer new.
	closeServer()
	s, _ = lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	orphan := filepath.Join(dir, "datasets", strings.Repeat("a", 64)+".parquet")
	if err := os.WriteFile(orphan, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	result, err := s.CollectGarbage(t.Context())
	if err != nil || result.DeletedDatasets != 0 || result.DeletedFiles != 1 {
		t.Fatalf("startup cleanup must not expire run intermediates: %+v %v", result, err)
	}
	plan, _, err := s.cleanup(t.Context(), keepRunsPerWorkflow, true, "")
	if err != nil {
		t.Fatal(err)
	}
	_, result, err = s.cleanup(t.Context(), keepRunsPerWorkflow, false, plan.Token)
	if err != nil {
		t.Fatal(err)
	}
	// The oldest run's intermediate (trim output) goes; everything else stays.
	oldest := runs[0]
	if len(oldest.StepDatasetIDs) != 2 || exists(oldest.StepDatasetIDs[0]) {
		t.Fatalf("oldest intermediate kept: %+v", oldest.StepDatasetIDs)
	}
	if result.DeletedDatasets != 1 || result.DeletedFiles != 0 || result.FreedBytes == 0 {
		t.Fatalf("gc result: %+v", result)
	}
	for _, run := range runs {
		if !exists(run.InputDatasetID) || !exists(run.OutputDatasetID) {
			t.Fatalf("run history lost for %s", run.ID)
		}
	}
	for _, id := range runs[2].StepDatasetIDs {
		if !exists(id) {
			t.Fatalf("recent step cache lost: %s", id)
		}
	}
	for _, ds := range imports {
		if !exists(ds.ID) {
			t.Fatalf("import %s deleted", ds.ID)
		}
	}
	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Fatal("orphan snapshot not removed")
	}
	if again, _ := s.CollectGarbage(t.Context()); again.DeletedDatasets != 0 || again.DeletedFiles != 0 {
		t.Fatalf("second gc not idempotent: %+v", again)
	}

	// A dataset a saved run still uses is refused, and its snapshot kept.
	referenced := imports[0].SnapshotPath
	if status, _ := deleteStatus(t, s, imports[0].ID); status != http.StatusConflict {
		t.Fatalf("referenced dataset delete: status %d, want 409", status)
	}
	if _, err := os.Stat(referenced); err != nil {
		t.Fatalf("referenced snapshot removed: %v", err)
	}

	// Deleting an unreferenced dataset removes its snapshot file.
	loose := replayImport(t, s, dir, "loose.csv", "name\n d \n")
	path := loose.SnapshotPath
	lifecycleRequest(t, s, http.MethodDelete, "/datasets/"+loose.ID, nil, nil)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("snapshot file survived dataset deletion")
	}

	var usage DiskUsage
	lifecycleRequest(t, s, http.MethodGet, "/maintenance/disk", nil, &usage)
	if usage.SnapshotBytes == 0 || usage.DatabaseBytes == 0 || usage.FreeBytes == 0 || usage.DataDir != dir {
		t.Fatalf("disk usage: %+v", usage)
	}
}

func TestMaintenanceDefersWhileImportPublishesSnapshot(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	input := filepath.Join(dir, "input.csv")
	if err := os.WriteFile(input, []byte("name\nAda\n"), 0600); err != nil {
		t.Fatal(err)
	}

	// Reserve the store's only connection to pause the real importer after
	// the final Parquet rename, but before it can commit dataset metadata.
	conn, err := s.store.DB().Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	type result struct {
		ds  *domain.Dataset
		err error
	}
	imported := make(chan result, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ds, err := s.importDataset(t.Context(), domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: input}, "")
		imported <- result{ds, err}
	}()
	defer func() {
		_ = conn.Close()
		<-done
	}()

	deadline := time.After(5 * time.Second)
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	var snapshot string
	for snapshot == "" {
		select {
		case <-deadline:
			t.Fatal("import did not publish a snapshot before saving metadata")
		case early := <-imported:
			t.Fatalf("import finished before metadata was unblocked: %+v", early)
		case <-ticker.C:
			paths, err := filepath.Glob(filepath.Join(dir, "datasets", "[0-9a-f]*.parquet"))
			if err != nil {
				t.Fatal(err)
			}
			if len(paths) > 0 {
				snapshot = paths[0]
			}
		}
	}

	// If a handler regresses and waits on SQLite, unblock it so the test
	// fails on the response rather than hanging until the suite timeout.
	unblock := time.AfterFunc(5*time.Second, func() { _ = conn.Close() })
	defer unblock.Stop()
	for _, req := range []*http.Request{
		httptest.NewRequest(http.MethodPost, "/maintenance/retention", strings.NewReader(`{"keepRecent":2}`)),
		httptest.NewRequest(http.MethodPost, "/maintenance/backup", strings.NewReader(fmt.Sprintf(`{"path":%q}`, filepath.Join(t.TempDir(), "backup.tar.gz")))),
		httptest.NewRequest(http.MethodDelete, "/datasets/not-yet-published", nil),
	} {
		rec := httptest.NewRecorder()
		s.mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusConflict {
			t.Fatalf("%s %s: expected a retryable conflict, got %d: %s", req.Method, req.URL, rec.Code, rec.Body.String())
		}
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	got := <-imported
	if got.err != nil {
		t.Fatal(got.err)
	}
	if got.ds.SnapshotPath != snapshot {
		t.Fatalf("import snapshot = %q, want %q", got.ds.SnapshotPath, snapshot)
	}
	var preview cleanupPlan
	lifecycleRequest(t, s, http.MethodPost, "/maintenance/retention", map[string]any{"keepRecent": 2}, &preview)
	lifecycleRequest(t, s, http.MethodPost, "/maintenance/retention", map[string]any{"keepRecent": 2, "token": preview.Token}, nil)
	rows, _, err := s.getDatasetPage(t.Context(), got.ds.ID, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0]["name"] != "Ada" {
		t.Fatalf("snapshot was not readable after cleanup: %+v", rows)
	}
}

// Snapshot paths are stored relative to the data directory, so a moved
// directory still opens its datasets.
func TestDataDirectoryIsPortable(t *testing.T) {
	dir := t.TempDir()
	s, closeServer := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	ds := importLifecycleCSV(t, s, dir)
	closeServer()
	moved := filepath.Join(t.TempDir(), "moved")
	if err := os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	s2, _ := lifecycleServer(t, filepath.Join(moved, "metadata.db"))
	page := lifecycleRows(t, s2, ds.ID)
	if len(page.Rows) != 3 {
		t.Fatalf("moved data directory lost rows: %+v", page)
	}
}

// Spill directories go under <data>/tmp and stale ones are swept at startup.
func TestStartupSweepsStaleSpillDirectories(t *testing.T) {
	dir := t.TempDir()
	stale := filepath.Join(dir, "tmp", "datamancer-duckdb-4242")
	if err := os.MkdirAll(stale, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stale, "spill.tmp"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatal("stale spill directory survived startup")
	}
	entries, err := os.ReadDir(filepath.Join(dir, "tmp"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected one live spill directory under <data>/tmp: %v, %v", entries, err)
	}
	_ = s
}

// A backup restores into a new directory and opens there; restoring refuses
// non-empty targets and archives with unexpected entries.
func TestBackupAndRestore(t *testing.T) {
	dir := t.TempDir()
	s, closeServer := lifecycleServer(t, filepath.Join(dir, "datamancer.db"))
	ds := importLifecycleCSV(t, s, dir)
	archive := filepath.Join(t.TempDir(), "backup.tar.gz")
	lifecycleRequest(t, s, http.MethodPost, "/maintenance/backup", map[string]any{"path": archive}, nil)
	closeServer()

	restored := filepath.Join(t.TempDir(), "restored")
	if err := backup.Restore(archive, restored); err != nil {
		t.Fatal(err)
	}
	s2, _ := lifecycleServer(t, filepath.Join(restored, backup.DatabaseName))
	if page := lifecycleRows(t, s2, ds.ID); len(page.Rows) != 3 {
		t.Fatalf("restored rows: %+v", page)
	}
	if err := backup.Restore(archive, restored); err == nil {
		t.Fatal("restore into a non-empty directory accepted")
	}

	evil := filepath.Join(t.TempDir(), "evil.tar.gz")
	f, _ := os.Create(evil)
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	_ = tw.WriteHeader(&tar.Header{Name: "datasets/../../escape.parquet", Mode: 0600, Size: 1, Typeflag: tar.TypeReg})
	_, _ = tw.Write([]byte("x"))
	tw.Close()
	gz.Close()
	f.Close()
	if err := backup.Restore(evil, filepath.Join(t.TempDir(), "x")); err == nil {
		t.Fatal("path-traversal entry accepted")
	}
}
