// Package backup archives and restores a Datamancer data directory.
//
// An archive (.tar.gz) holds a consistent copy of the metadata database
// (SQLite VACUUM INTO, which includes WAL contents) and every dataset
// snapshot. Snapshot paths are stored relative to the data directory, so an
// archive can be restored anywhere.
package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"datamancer/src/backend/datalock"

	_ "modernc.org/sqlite" // archive verification
)

// DatabaseName is the metadata database's name inside an archive.
const DatabaseName = "datamancer.db"

// Create writes a backup of a live data directory to dest. db is an open
// connection to the metadata database in dataDir.
func Create(ctx context.Context, db *sql.DB, dataDir, dest string) error {
	tmpDir, err := os.MkdirTemp(filepath.Dir(dest), ".datamancer-backup-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)
	dbCopy := filepath.Join(tmpDir, DatabaseName)
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", dbCopy); err != nil {
		return fmt.Errorf("backup: copy database: %w", err)
	}
	data, err := os.OpenRoot(dataDir)
	if err != nil {
		return err
	}
	defer data.Close()
	staging, err := os.OpenRoot(tmpDir)
	if err != nil {
		return err
	}
	defer staging.Close()
	file, err := os.CreateTemp(tmpDir, "archive-*.tmp")
	if err != nil {
		return err
	}
	partial := file.Name()
	gz := gzip.NewWriter(file)
	archive := tar.NewWriter(gz)
	add := func(root *os.Root, name string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		src, err := root.Open(filepath.FromSlash(name))
		if err != nil {
			return err
		}
		defer src.Close()
		info, err := src.Stat()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("backup: %s is not a regular file", name)
		}
		header, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		header.Name = name
		if err := archive.WriteHeader(header); err != nil {
			return err
		}
		_, err = io.Copy(archive, src)
		return err
	}
	if err := add(staging, DatabaseName); err != nil {
		file.Close()
		return err
	}
	entries, err := fs.ReadDir(data.FS(), "datasets")
	if err != nil && !os.IsNotExist(err) {
		file.Close()
		return err
	}
	archivedSnapshots := make(map[string]struct{})
	for _, e := range entries {
		name := "datasets/" + e.Name()
		// Snapshots are immutable once published; temporary files are skipped.
		if !e.Type().IsRegular() || !archiveSnapshotName(name) || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if err := add(data, name); err != nil {
			file.Close()
			return err
		}
		archivedSnapshots[name] = struct{}{}
	}
	if err := archive.Close(); err != nil {
		file.Close()
		return err
	}
	if err := gz.Close(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	// Check the exact database copy and paths written, not the live directory,
	// which can change independently of either part of the archive.
	capturedDB, err := sql.Open("sqlite", dbCopy)
	if err != nil {
		return fmt.Errorf("backup: open database copy: %w", err)
	}
	defer capturedDB.Close()
	if err := verifySnapshotReferences(ctx, capturedDB, func(path string) bool {
		_, archived := archivedSnapshots[path]
		return archived
	}); err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	return os.Rename(partial, dest)
}

const restoreStagingName = ".datamancer-restore"
const restorePublishMarker = ".publishing"

// Restore extracts an archive into an empty dataDir under its writer lock.
// It rolls back any interrupted restore before staging and verifying the
// requested archive. The publishing marker is removed only once both the
// snapshots and the database are in place.
func Restore(archivePath, dataDir string) (err error) {
	lock, err := datalock.Acquire(dataDir)
	if err != nil {
		return fmt.Errorf("restore: %w", err)
	}
	defer lock.Close()
	if err := resetRestoreDestination(dataDir); err != nil {
		return fmt.Errorf("restore: %w", err)
	}

	// Staging inside dataDir keeps every rename on one filesystem.
	staging := filepath.Join(dataDir, restoreStagingName)
	if err := os.Mkdir(staging, 0700); err != nil {
		return fmt.Errorf("restore: %w", err)
	}
	defer func() {
		if err != nil {
			if cleanupErr := resetRestoreDestination(dataDir); cleanupErr != nil {
				err = errors.Join(err, fmt.Errorf("restore: clean up: %w", cleanupErr))
			}
		} else {
			_ = os.RemoveAll(staging)
		}
	}()
	if err := extract(archivePath, staging); err != nil {
		return err
	}
	if err := verifyDataDir(staging); err != nil {
		return err
	}

	if err := publishRestore(dataDir); err != nil {
		return fmt.Errorf("restore: publish: %w", err)
	}
	return nil
}

func publishRestore(dataDir string) error {
	root, err := os.OpenRoot(dataDir)
	if err != nil {
		return err
	}
	defer root.Close()
	marker := filepath.Join(restoreStagingName, restorePublishMarker)
	if err := writeEntry(root, marker, strings.NewReader("")); err != nil {
		return err
	}
	// A database is never visible before its snapshots are in place.
	for _, name := range []string{"datasets", DatabaseName} {
		if err := root.Rename(filepath.Join(restoreStagingName, name), name); err != nil {
			return err
		}
	}
	return root.Remove(marker) // commit
}

// CheckRestorePending prevents backend startup from writing to an interrupted
// restore. The caller must hold the data directory's writer lock.
func CheckRestorePending(dataDir string) error {
	root, err := os.OpenRoot(dataDir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	pending, err := restorePending(root)
	if err != nil {
		return err
	}
	if !pending {
		if _, err := root.Lstat(restoreStagingName); err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		// Without a marker, either staging never finished or publication
		// committed and only staging cleanup was interrupted.
		if _, err := root.Lstat(DatabaseName); err == nil || !os.IsNotExist(err) {
			return err
		}
	}
	return fmt.Errorf("restore interrupted in %q; retry the restore before opening Datamancer", dataDir)
}

func restorePending(root *os.Root) (bool, error) {
	staging, err := root.Lstat(restoreStagingName)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !staging.IsDir() {
		return false, fmt.Errorf("restore staging must be a directory")
	}
	marker, err := root.Lstat(filepath.Join(restoreStagingName, restorePublishMarker))
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !marker.Mode().IsRegular() {
		return false, fmt.Errorf("restore marker must be a regular file")
	}
	return true, nil
}

// resetRestoreDestination only removes published paths if our marker is still
// present. Rollback removes the database first and keeps the marker until
// both paths are gone, so another interruption can be retried as well.
func resetRestoreDestination(dataDir string) error {
	root, err := os.OpenRoot(dataDir)
	if err != nil {
		return err
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return fmt.Errorf("read destination: %w", err)
	}
	pending, err := restorePending(root)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if name == datalock.FileName || (name == restoreStagingName && entry.IsDir()) ||
			(pending && (name == "datasets" || name == DatabaseName)) {
			continue
		}
		return fmt.Errorf("%s is not empty; restore into a new directory", dataDir)
	}
	if pending {
		if err := root.Remove(DatabaseName); err != nil && !os.IsNotExist(err) {
			return err
		}
		if err := root.RemoveAll("datasets"); err != nil {
			return err
		}
	}
	return root.RemoveAll(restoreStagingName)
}

// Verify checks an archive without restoring it: every entry is readable, the
// metadata database passes SQLite's integrity check, and every snapshot the
// database references is present.
func Verify(archivePath string) error {
	staging, err := os.MkdirTemp("", "datamancer-verify-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	if err := extract(archivePath, staging); err != nil {
		return err
	}
	return verifyDataDir(staging)
}

// extract unpacks an archive into the empty directory dir, accepting only the
// database and top-level dataset snapshots.
func extract(archivePath, dir string) error {
	file, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer file.Close()
	gz, err := gzip.NewReader(file)
	if err != nil {
		return fmt.Errorf("restore: %w", err)
	}
	defer gz.Close() //nolint:errcheck // the checksum is verified by reading, not by Close
	archive := tar.NewReader(gz)
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.Mkdir("datasets", 0700); err != nil {
		return err
	}
	sawDatabase := false
	for {
		header, err := archive.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("restore: archive is damaged or incomplete: %w", err)
		}
		if header.Typeflag != tar.TypeReg || (header.Name != DatabaseName && !archiveSnapshotName(header.Name)) {
			return fmt.Errorf("restore: unexpected archive entry %q", header.Name)
		}
		name := filepath.FromSlash(header.Name)
		if err := writeEntry(root, name, archive); err != nil {
			return fmt.Errorf("restore: archive is damaged or incomplete: %s: %w", header.Name, err)
		}
		sawDatabase = sawDatabase || name == DatabaseName
	}
	// tar stops at its end marker, before gzip necessarily reads and checks
	// its footer. Reading through gzip EOF detects a missing or bad checksum.
	const maxTarPadding = 64 << 10
	n, err := io.Copy(io.Discard, io.LimitReader(gz, maxTarPadding+1))
	if err != nil {
		return fmt.Errorf("restore: archive is damaged or incomplete: %w", err)
	}
	if n > maxTarPadding {
		return fmt.Errorf("restore: excessive padding after archive end")
	}
	if !sawDatabase {
		return fmt.Errorf("restore: archive has no %s", DatabaseName)
	}
	return nil
}

// Archive names use slash separators and contain only top-level snapshots.
func archiveSnapshotName(name string) bool {
	prefix, leaf, ok := strings.Cut(name, "/")
	return ok && prefix == "datasets" && filepath.IsLocal(leaf) && !strings.ContainsAny(leaf, `/\:`) && strings.HasSuffix(leaf, ".parquet")
}

func writeEntry(root *os.Root, name string, r io.Reader) error {
	out, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, r); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// verifyDataDir checks an extracted data directory's database and that each
// relative snapshot path it records exists.
func verifyDataDir(dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	db, err := sql.Open("sqlite", filepath.Join(dir, DatabaseName))
	if err != nil {
		return fmt.Errorf("restore: open database: %w", err)
	}
	defer db.Close()
	var integrity string
	if err := db.QueryRow("PRAGMA integrity_check").Scan(&integrity); err != nil {
		return fmt.Errorf("restore: database is unreadable: %w", err)
	}
	if integrity != "ok" {
		return fmt.Errorf("restore: database failed its integrity check: %s", integrity)
	}
	if err := verifySnapshotReferences(context.Background(), db, func(path string) bool {
		info, err := root.Lstat(filepath.FromSlash(path))
		return err == nil && info.Mode().IsRegular()
	}); err != nil {
		return fmt.Errorf("restore: %w", err)
	}
	return nil
}

// verifySnapshotReferences checks database references against archive paths.
func verifySnapshotReferences(ctx context.Context, db *sql.DB, containsSnapshot func(string) bool) error {
	rows, err := db.QueryContext(ctx, `SELECT id, json_extract(data, '$.snapshotPath') FROM datasets
		WHERE coalesce(json_extract(data, '$.snapshotPath'), '') != ''`)
	if err != nil {
		return fmt.Errorf("read datasets: %w", err)
	}
	defer rows.Close()
	var missingCount int
	var firstMissingID string
	for rows.Next() {
		var id, path string
		if err := rows.Scan(&id, &path); err != nil {
			return fmt.Errorf("read dataset snapshot reference: %w", err)
		}
		if filepath.IsAbs(path) {
			return fmt.Errorf("dataset %q records an absolute snapshot path", id)
		}
		path = filepath.ToSlash(path)
		if !archiveSnapshotName(path) {
			return fmt.Errorf("dataset %q records an invalid relative snapshot path", id)
		}
		if !containsSnapshot(path) {
			if missingCount == 0 {
				firstMissingID = id
			}
			missingCount++
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read datasets: %w", err)
	}
	if missingCount > 0 {
		return fmt.Errorf("archive is missing %d dataset snapshot(s), e.g. dataset %q", missingCount, firstMissingID)
	}
	return nil
}
