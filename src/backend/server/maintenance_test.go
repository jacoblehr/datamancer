package server

import (
	"archive/tar"
	"compress/gzip"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"refinery/src/backend/backup"
	"refinery/src/backend/domain"
)

func TestGarbageCollectionKeepsHistoryAndRecentCache(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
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
	orphan := filepath.Join(dir, "datasets", "orphan.parquet")
	if err := os.WriteFile(orphan, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	result, err := s.CollectGarbage(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	// The oldest run's intermediate (trim output) goes; everything else stays.
	oldest := runs[0]
	if len(oldest.StepDatasetIDs) != 2 || exists(oldest.StepDatasetIDs[0]) {
		t.Fatalf("oldest intermediate kept: %+v", oldest.StepDatasetIDs)
	}
	if result.DeletedDatasets != 1 || result.DeletedFiles != 1 || result.FreedBytes == 0 {
		t.Fatalf("gc result: %+v", result)
	}
	for _, run := range runs {
		if !exists(run.InputDatasetID) || !exists(run.Artifacts[0].Meta["datasetId"].(string)) {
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

	// Deleting a dataset removes its snapshot file.
	path := imports[0].SnapshotPath
	lifecycleRequest(t, s, http.MethodDelete, "/datasets/"+imports[0].ID, nil, nil)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("snapshot file survived dataset deletion")
	}

	var usage DiskUsage
	lifecycleRequest(t, s, http.MethodGet, "/maintenance/disk", nil, &usage)
	if usage.SnapshotBytes == 0 || usage.DatabaseBytes == 0 || usage.FreeBytes == 0 || usage.DataDir != dir {
		t.Fatalf("disk usage: %+v", usage)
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
	stale := filepath.Join(dir, "tmp", "refinery-duckdb-crashed")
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
	s, closeServer := lifecycleServer(t, filepath.Join(dir, "refinery.db"))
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
