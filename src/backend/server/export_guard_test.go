package server

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"datamancer/src/backend/domain"
)

func TestExportRejectsUnsafeOrUnsupportedTargets(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "data"), 0o700); err != nil {
		t.Fatal(err)
	}
	s, _ := lifecycleServer(t, filepath.Join(dir, "data", "datamancer.db"))
	ds := importLifecycleCSV(t, s, dir)
	snapshots := filepath.Dir(ds.SnapshotPath)
	if err := os.MkdirAll(filepath.Join(snapshots, "nested"), 0o700); err != nil {
		t.Fatal(err)
	}
	cases := []struct{ name, path, want string }{
		{"into the snapshot directory", filepath.Join(snapshots, "out.csv"), "outside Datamancer’s private data folder"},
		{"below the snapshot directory", filepath.Join(snapshots, "nested", "out.csv"), "outside Datamancer’s private data folder"},
		{"over a snapshot", ds.SnapshotPath, "outside Datamancer’s private data folder"},
		{"unsupported format", filepath.Join(dir, "out.txt"), "unsupported export format"},
	}
	for _, tc := range cases {
		err := s.exportDataset(context.Background(), ds.ID, domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: tc.path})
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error = %v, want %q", tc.name, err, tc.want)
		}
	}
	// A sibling directory whose name merely starts with the data folder's
	// name is not inside it.
	sibling := filepath.Join(dir, "data-exports")
	if err := os.MkdirAll(sibling, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"csv", "xlsx", "parquet"} {
		out := filepath.Join(sibling, "out."+format)
		if err := s.exportDataset(context.Background(), ds.ID, domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: out}); err != nil {
			t.Fatalf("export %s: %v", format, err)
		}
	}
	entries, err := os.ReadDir(sibling)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 {
		t.Fatalf("export left temporary files: %v", entries)
	}
	// The snapshot is unchanged and still readable.
	if got := lifecycleRows(t, s, ds.ID); got.Total != 3 {
		t.Fatalf("snapshot after exports: %+v", got)
	}
}
