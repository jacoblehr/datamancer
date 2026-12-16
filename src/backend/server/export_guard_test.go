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
	s, _ := lifecycleServer(t, filepath.Join(dir, "datamancer.db"))
	ds := importLifecycleCSV(t, s, dir)
	snapshots := filepath.Dir(ds.SnapshotPath)
	if err := os.MkdirAll(filepath.Join(snapshots, "nested"), 0o700); err != nil {
		t.Fatal(err)
	}
	cases := []struct{ name, path, want string }{
		{"into the snapshot directory", filepath.Join(snapshots, "out.csv"), "outside the private dataset snapshot directory"},
		{"below the snapshot directory", filepath.Join(snapshots, "nested", "out.csv"), "outside the private dataset snapshot directory"},
		{"over a snapshot", ds.SnapshotPath, "outside the private dataset snapshot directory"},
		{"unsupported format", filepath.Join(dir, "out.txt"), "unsupported export format"},
	}
	for _, tc := range cases {
		err := s.exportDataset(context.Background(), ds.ID, domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: tc.path})
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error = %v, want %q", tc.name, err, tc.want)
		}
	}
	// A sibling directory whose name merely starts with the snapshot
	// directory's name is not inside it.
	sibling := snapshots + "-exports"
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
