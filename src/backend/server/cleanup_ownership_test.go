package server

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/events"
	"datamancer/src/backend/store"
)

func plantFile(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * orphanTempAge)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	return path
}

func symlinkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
}

func openCleanupStore(t *testing.T, dir string) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(dir, "metadata.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestStartupCleanupDeletesOnlyOwnFiles(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	hash := strings.Repeat("0f", 32)
	datasets, tmp := filepath.Join(dir, "datasets"), filepath.Join(dir, "tmp")
	target := plantFile(t, filepath.Join(outside, "target", "keep.parquet"))

	foreign := []string{target}
	for _, name := range []string{
		"datasets/notes.txt", "datasets/mine.parquet", "datasets/.snapshot-mine.parquet",
		"datasets/" + hash + ".parquet.bak", "datasets/sub/" + hash + ".parquet",
		"tmp/keep.txt", "tmp/project/keep.txt", "tmp/datamancer-duckdb-notes/keep.txt",
		"tmp/datamancer-duckdb-7", // a file, not a spill directory
	} {
		foreign = append(foreign, plantFile(t, filepath.Join(dir, name)))
	}
	// Links carrying owned names survive, as do their targets.
	links := []string{filepath.Join(datasets, hash+".parquet"), filepath.Join(tmp, "datamancer-duckdb-1")}
	symlinkOrSkip(t, target, links[0])
	symlinkOrSkip(t, filepath.Dir(target), links[1])

	junk := []string{
		plantFile(t, filepath.Join(datasets, strings.Repeat("ab", 32)+".parquet")),
		plantFile(t, filepath.Join(datasets, ".snapshot-123.parquet")),
		plantFile(t, filepath.Join(datasets, "tmp_.snapshot-123.parquet")),
		filepath.Dir(plantFile(t, filepath.Join(tmp, "datamancer-duckdb-123", "spill"))),
	}
	// A link inside an owned spill directory is removed, not followed.
	symlinkOrSkip(t, filepath.Dir(target), filepath.Join(junk[3], "link"))

	// Orphans are only reclaimed from an existing database with datasets.
	first := openCleanupStore(t, dir)
	if err := first.SaveDataset(&domain.Dataset{ID: "ds", Name: "ds"}); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := New(openCleanupStore(t, dir), events.New())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	result, err := s.CollectGarbage(t.Context())
	if err != nil || result.DeletedFiles != 3 {
		t.Fatalf("cleanup: %+v %v", result, err)
	}
	for _, path := range append(foreign, links...) {
		if _, err := os.Lstat(path); err != nil {
			t.Errorf("foreign path removed: %v", err)
		}
	}
	for _, path := range junk {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Errorf("own junk kept: %s (%v)", path, err)
		}
	}
}

func TestStartupRefusesSymlinkedCleanupDirs(t *testing.T) {
	for _, name := range []string{"datasets", "tmp"} {
		t.Run(name, func(t *testing.T) {
			dir, outside := t.TempDir(), t.TempDir()
			kept := []string{
				plantFile(t, filepath.Join(outside, strings.Repeat("a", 64)+".parquet")),
				plantFile(t, filepath.Join(outside, "datamancer-duckdb-1", "spill")),
			}
			symlinkOrSkip(t, outside, filepath.Join(dir, name))
			s, err := New(openCleanupStore(t, dir), events.New())
			if err == nil {
				_ = s.Close()
				t.Fatal("symlinked directory accepted")
			}
			if !strings.Contains(err.Error(), "symlink") {
				t.Fatal(err)
			}
			for _, path := range kept {
				if _, err := os.Stat(path); err != nil {
					t.Errorf("symlink target touched: %v", err)
				}
			}
		})
	}
}

func TestCleanupRefusesDatasetsSwappedForSymlink(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	kept := plantFile(t, filepath.Join(outside, strings.Repeat("a", 64)+".parquet"))
	if err := os.RemoveAll(filepath.Join(dir, "datasets")); err != nil {
		t.Fatal(err)
	}
	symlinkOrSkip(t, outside, filepath.Join(dir, "datasets"))
	if _, err := s.CollectGarbage(t.Context()); err == nil {
		t.Fatal("cleanup followed a symlinked datasets directory")
	}
	if _, err := os.Stat(kept); err != nil {
		t.Fatal(err)
	}
}

func TestOrphansKeptWithNewOrEmptyDatabase(t *testing.T) {
	for _, tc := range []struct {
		name            string
		reopen, dataset bool
	}{
		{name: "just created, with a dataset", dataset: true},
		{name: "existing, without datasets", reopen: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			orphan := plantFile(t, filepath.Join(dir, "datasets", strings.Repeat("a", 64)+".parquet"))
			st := openCleanupStore(t, dir)
			if tc.reopen {
				if err := st.Close(); err != nil {
					t.Fatal(err)
				}
				st = openCleanupStore(t, dir)
			}
			if tc.dataset {
				if err := st.SaveDataset(&domain.Dataset{ID: "ds", Name: "ds"}); err != nil {
					t.Fatal(err)
				}
			}
			s, err := New(st, events.New())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = s.Close() })
			result, err := s.CollectGarbage(t.Context())
			if err != nil || result.DeletedFiles != 0 {
				t.Fatalf("cleanup: %+v %v", result, err)
			}
			if _, err := os.Stat(orphan); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestDeleteDatasetRemovesOnlyOwnedSnapshots(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	name := strings.Repeat("a", 64) + ".parquet"
	datasets := filepath.Join(dir, "datasets")
	foreign := []string{
		plantFile(t, filepath.Join(outside, name)),
		plantFile(t, filepath.Join(outside, "datasets", name)),
		plantFile(t, filepath.Join(dir, name)),
		plantFile(t, filepath.Join(datasets, "sub", name)),
		plantFile(t, filepath.Join(datasets, "mine.parquet")),
	}
	remove := func(id, path string) {
		t.Helper()
		ds := &domain.Dataset{ID: id, Name: id, SnapshotPath: path}
		if err := s.store.SaveDataset(ds); err != nil {
			t.Fatal(err)
		}
		lifecycleRequest(t, s, http.MethodDelete, "/datasets/"+id, nil, nil)
		if _, err := s.store.GetDataset(id); err == nil {
			t.Fatalf("%s: metadata kept", id)
		}
	}
	for i, path := range foreign {
		remove(fmt.Sprint("foreign-", i), path)
		if _, err := os.Stat(path); err != nil {
			t.Errorf("foreign file removed: %v", err)
		}
	}
	owned := plantFile(t, filepath.Join(datasets, strings.Repeat("b", 64)+".parquet"))
	remove("owned", owned)
	if _, err := os.Stat(owned); !os.IsNotExist(err) {
		t.Errorf("owned snapshot kept: %v", err)
	}
	// A datasets/ swapped for a symlink while running is not deleted through.
	if err := os.RemoveAll(datasets); err != nil {
		t.Fatal(err)
	}
	symlinkOrSkip(t, outside, datasets)
	remove("linked", filepath.Join(datasets, name))
	if _, err := os.Stat(foreign[0]); err != nil {
		t.Errorf("symlink target removed: %v", err)
	}
}
