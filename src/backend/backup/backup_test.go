package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"datamancer/src/backend/datalock"
	"datamancer/src/backend/domain"
	"datamancer/src/backend/store"
)

// liveDataDir builds a data directory with one dataset snapshot and returns
// a backup archive of it.
func liveDataDir(t *testing.T) (archive string) {
	t.Helper()
	dataDir := t.TempDir()
	st, err := store.Open(filepath.Join(dataDir, DatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close() //nolint:errcheck
	snapshot := st.DatasetSnapshotPath("ds-1")
	if err := os.MkdirAll(filepath.Dir(snapshot), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(snapshot, []byte("PAR1 snapshot bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveDataset(&domain.Dataset{ID: "ds-1", Name: "orders", SnapshotPath: snapshot}); err != nil {
		t.Fatal(err)
	}
	archive = filepath.Join(t.TempDir(), "backup.tar.gz")
	if err := Create(context.Background(), st.DB(), dataDir, archive); err != nil {
		t.Fatal(err)
	}
	return archive
}

// onlyLockLeft reports whether dir holds nothing but the writer lock.
func onlyLockLeft(t *testing.T, dir string) bool {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != datalock.FileName {
			return false
		}
	}
	return true
}

func TestRestoreRoundTripPreservesFindingsRunMetadata(t *testing.T) {
	dataDir := t.TempDir()
	st, err := store.Open(filepath.Join(dataDir, DatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	findingsPath := st.DatasetSnapshotPath("findings-1")
	if err := os.MkdirAll(filepath.Dir(findingsPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(findingsPath, []byte("PAR1 findings bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveDataset(&domain.Dataset{ID: "findings-1", Name: "findings", SnapshotPath: findingsPath}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveWorkflow(&domain.Workflow{ID: "wf"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveRun(&domain.Run{ID: "failed-run", WorkflowID: "wf", Status: domain.RunStatusFailed, CompareSummaries: map[string]domain.CompareSummary{"compare": {StepID: "compare", FindingsDataset: "findings-1", Missing: 1}}}); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "findings-backup.tar.gz")
	if err := Create(context.Background(), st.DB(), dataDir, archive); err != nil {
		t.Fatal(err)
	}
	st.Close() //nolint:errcheck
	dest := filepath.Join(t.TempDir(), "restored")
	if err := Restore(archive, dest); err != nil {
		t.Fatal(err)
	}
	restored, err := store.Open(filepath.Join(dest, DatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close() //nolint:errcheck
	run, err := restored.GetRun("failed-run")
	if err != nil || run.CompareSummaries["compare"].FindingsDataset != "findings-1" {
		t.Fatalf("restored findings metadata: %v %+v", err, run)
	}
	if got, err := os.ReadFile(restored.DatasetSnapshotPath("findings-1")); err != nil || string(got) != "PAR1 findings bytes" {
		t.Fatalf("restored findings snapshot: %q %v", got, err)
	}
}

func TestCreateMissingSnapshotPreservesDestination(t *testing.T) {
	// Leave one database reference dangling while another snapshot is available.
	dataDir := t.TempDir()
	st, err := store.Open(filepath.Join(dataDir, DatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close() //nolint:errcheck

	const missingID = "missing\ndataset"
	if err := st.SaveDataset(&domain.Dataset{ID: missingID, Name: "orders", SnapshotPath: st.DatasetSnapshotPath(missingID)}); err != nil {
		t.Fatal(err)
	}
	available := st.DatasetSnapshotPath("available")
	if err := os.MkdirAll(filepath.Dir(available), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(available, []byte("PAR1 snapshot bytes"), 0600); err != nil {
		t.Fatal(err)
	}

	destDir := t.TempDir()
	dest := filepath.Join(destDir, "backup.tar.gz")
	const original = "pre-existing backup"
	if err := os.WriteFile(dest, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Create(t.Context(), st.DB(), dataDir, dest); err == nil || !strings.Contains(err.Error(), `missing 1 dataset snapshot(s), e.g. dataset "missing\ndataset"`) {
		t.Errorf("Create error = %v; want missing snapshot with a quoted dataset ID", err)
	}
	if got, err := os.ReadFile(dest); err != nil || string(got) != original {
		t.Errorf("existing backup changed: read error = %v", err)
	}
	if entries, err := os.ReadDir(destDir); err != nil || len(entries) != 1 {
		t.Errorf("backup staging left behind: entries = %v, error = %v", entries, err)
	}
}

func TestRestoreRoundTrip(t *testing.T) {
	// Create must still produce an archive that verifies and restores its data.
	archive := liveDataDir(t)
	if err := Verify(archive); err != nil {
		t.Fatalf("verify: %v", err)
	}
	dest := filepath.Join(t.TempDir(), "restored")
	if err := Restore(archive, dest); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(dest, DatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close() //nolint:errcheck
	ds, err := st.GetDataset("ds-1")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(ds.SnapshotPath); err != nil || string(got) != "PAR1 snapshot bytes" {
		t.Fatalf("restored snapshot %q: %q, %v", ds.SnapshotPath, got, err)
	}
}

func TestTruncatedArchiveLeavesDestinationRetryable(t *testing.T) {
	archive := liveDataDir(t)
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	truncated := filepath.Join(t.TempDir(), "truncated.tar.gz")
	if err := os.WriteFile(truncated, data[:len(data)/2], 0600); err != nil {
		t.Fatal(err)
	}
	if err := Verify(truncated); err == nil {
		t.Fatal("verify accepted a truncated archive")
	}
	dest := filepath.Join(t.TempDir(), "restored")
	if err := Restore(truncated, dest); err == nil || !strings.Contains(err.Error(), "damaged or incomplete") {
		t.Fatalf("restore truncated: %v", err)
	}
	if !onlyLockLeft(t, dest) {
		t.Fatal("failed restore left files behind")
	}
	if err := Restore(archive, dest); err != nil {
		t.Fatalf("retry after failure: %v", err)
	}
}

func TestInterruptedRestoreCanBeRetried(t *testing.T) {
	archive := liveDataDir(t)
	for moved, checkpoint := range []string{"during staging", "before publishing", "after datasets", "after database"} {
		t.Run(checkpoint, func(t *testing.T) {
			dest := t.TempDir()
			staging := filepath.Join(dest, restoreStagingName)
			if err := os.Mkdir(staging, 0700); err != nil {
				t.Fatal(err)
			}
			if err := extract(archive, staging); err != nil {
				t.Fatal(err)
			}
			if moved > 0 {
				if err := os.WriteFile(filepath.Join(staging, restorePublishMarker), nil, 0600); err != nil {
					t.Fatal(err)
				}
				for _, name := range []string{"datasets", DatabaseName}[:moved-1] {
					if err := os.Rename(filepath.Join(staging, name), filepath.Join(dest, name)); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := CheckRestorePending(dest); err == nil {
				t.Fatalf("backend may open interrupted restore at %s", checkpoint)
			}
			// An unsuccessful retry must not leave any previous publication behind.
			if err := Restore(filepath.Join(dest, "missing.tar.gz"), dest); err == nil || !onlyLockLeft(t, dest) {
				t.Fatalf("failed retry should leave only the lock: %v", err)
			}
			if err := Restore(archive, dest); err != nil {
				t.Fatalf("retry interrupted restore: %v", err)
			}
			if err := verifyDataDir(dest); err != nil {
				t.Fatalf("retry published incomplete data: %v", err)
			}
			if err := CheckRestorePending(dest); err != nil {
				t.Fatalf("completed restore still marked pending: %v", err)
			}
		})
	}
}

func TestRestoreRecoveryRequiresWriterLock(t *testing.T) {
	archive := liveDataDir(t)
	dest := t.TempDir()
	lock, err := datalock.Acquire(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	staging := filepath.Join(dest, restoreStagingName)
	if err := os.Mkdir(staging, 0700); err != nil {
		t.Fatal(err)
	}
	if err := extract(archive, staging); err != nil {
		t.Fatal(err)
	}
	if err := Restore(archive, dest); !errors.Is(err, datalock.ErrInUse) {
		t.Fatalf("restore should refuse a live writer: %v", err)
	}
	if err := verifyDataDir(staging); err != nil {
		t.Fatalf("restore touched staging without the writer lock: %v", err)
	}
}

func TestRestoreDoesNotRollBackAfterCommit(t *testing.T) {
	archive := liveDataDir(t)
	dest := t.TempDir()
	if err := Restore(archive, dest); err != nil {
		t.Fatal(err)
	}
	// Simulate termination after removing the marker but before deleting staging.
	if err := os.Mkdir(filepath.Join(dest, restoreStagingName), 0700); err != nil {
		t.Fatal(err)
	}
	if err := CheckRestorePending(dest); err != nil {
		t.Fatalf("committed data should be usable: %v", err)
	}
	if err := Restore(archive, dest); err == nil || !strings.Contains(err.Error(), "not empty") {
		t.Fatalf("expected restore to protect committed data: %v", err)
	}
	if err := verifyDataDir(dest); err != nil {
		t.Fatalf("committed data did not survive: %v", err)
	}
}

func TestVerifyChecksGzipFooter(t *testing.T) {
	data, err := os.ReadFile(liveDataDir(t))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "backup.tar.gz")
	data[len(data)-8] ^= 1 // corrupt the checksum, not any tar entry
	for _, contents := range [][]byte{data, data[:len(data)-8]} {
		if err := os.WriteFile(path, contents, 0600); err != nil {
			t.Fatal(err)
		}
		if err := Verify(path); err == nil || !strings.Contains(err.Error(), "damaged or incomplete") {
			t.Fatalf("verify accepted a missing or corrupt gzip footer: %v", err)
		}
	}
}

// writeArchive builds an archive from name → contents.
func writeArchive(t *testing.T, files map[string][]byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "crafted.tar.gz")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0600, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []interface{ Close() error }{tw, gz, f} {
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

// extractDB returns the database bytes from a real archive.
func extractDB(t *testing.T, archive string) []byte {
	t.Helper()
	dir := t.TempDir()
	if err := extract(archive, dir); err != nil {
		t.Fatal(err)
	}
	db, err := os.ReadFile(filepath.Join(dir, DatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func TestRestoreRejectsMissingSnapshotsAndCorruptDatabase(t *testing.T) {
	db := extractDB(t, liveDataDir(t))
	cases := map[string]struct {
		files map[string][]byte
		want  string
	}{
		"missing snapshot": {map[string][]byte{DatabaseName: db}, "missing 1 dataset snapshot"},
		"corrupt database": {map[string][]byte{DatabaseName: []byte("not a database")}, "database"},
		"no database":      {map[string][]byte{"datasets/x.parquet": []byte("x")}, "has no datamancer.db"},
		"nested snapshot":  {map[string][]byte{"datasets/subfolder/x.parquet": []byte("x")}, "unexpected archive entry"},
		"unexpected entry": {map[string][]byte{"../escape": []byte("x")}, "unexpected archive entry"},
	}
	for name, tc := range cases {
		archive := writeArchive(t, tc.files)
		if err := Verify(archive); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: verify = %v, want %q", name, err, tc.want)
		}
		dest := filepath.Join(t.TempDir(), "restored")
		if err := Restore(archive, dest); err == nil {
			t.Errorf("%s: restore succeeded", name)
		} else if !onlyLockLeft(t, dest) {
			t.Errorf("%s: failed restore left files behind", name)
		}
	}
}

func TestRestoreRefusesAbsoluteSnapshotPath(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, DatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	outside := filepath.Join(t.TempDir(), "keep.parquet")
	if err := st.SaveDataset(&domain.Dataset{ID: "ds-1", Name: "orders", SnapshotPath: outside}); err != nil {
		t.Fatal(err)
	}
	// Build an invalid archive directly because Create also rejects this reference.
	dbCopy := filepath.Join(t.TempDir(), DatabaseName)
	if _, err := st.DB().ExecContext(t.Context(), "VACUUM INTO ?", dbCopy); err != nil {
		t.Fatal(err)
	}
	db, err := os.ReadFile(dbCopy)
	if err != nil {
		t.Fatal(err)
	}
	archive := writeArchive(t, map[string][]byte{DatabaseName: db})
	dest := t.TempDir()
	for _, err := range []error{Verify(archive), Restore(archive, dest)} {
		if err == nil || !strings.Contains(err.Error(), "absolute snapshot path") {
			t.Fatalf("absolute path accepted: %v", err)
		}
	}
	if !onlyLockLeft(t, dest) {
		t.Fatal("destination not left empty")
	}
}
