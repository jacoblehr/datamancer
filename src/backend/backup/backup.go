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
	"os"
	"path/filepath"
	"strings"

	"datamancer/src/backend/datalock"

	_ "modernc.org/sqlite" // archive verification
)

// DatabaseName is the metadata database's name inside an archive.
const DatabaseName = "datamancer.db"

// Create writes a backup of a live data directory to dest. db is an open
// connection to the metadata database at dbPath.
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
	partial := dest + ".partial"
	file, err := os.OpenFile(partial, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer os.Remove(partial)
	gz := gzip.NewWriter(file)
	archive := tar.NewWriter(gz)
	add := func(path, name string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		header, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		header.Name = name
		if err := archive.WriteHeader(header); err != nil {
			return err
		}
		src, err := os.Open(path)
		if err != nil {
			return err
		}
		defer src.Close()
		_, err = io.Copy(archive, src)
		return err
	}
	if err := add(dbCopy, DatabaseName); err != nil {
		file.Close()
		return err
	}
	entries, err := os.ReadDir(filepath.Join(dataDir, "datasets"))
	if err != nil && !os.IsNotExist(err) {
		file.Close()
		return err
	}
	for _, e := range entries {
		// Snapshots are immutable once published; temporary files are skipped.
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".parquet") || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if err := add(filepath.Join(dataDir, "datasets", e.Name()), "datasets/"+e.Name()); err != nil {
			file.Close()
			return err
		}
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

	if err := publishRestore(staging, dataDir); err != nil {
		return fmt.Errorf("restore: publish: %w", err)
	}
	return nil
}

func publishRestore(staging, dataDir string) error {
	marker := filepath.Join(staging, restorePublishMarker)
	if err := os.WriteFile(marker, nil, 0600); err != nil {
		return err
	}
	// A database is never visible before its snapshots are in place.
	for _, name := range []string{"datasets", DatabaseName} {
		if err := os.Rename(filepath.Join(staging, name), filepath.Join(dataDir, name)); err != nil {
			return err
		}
	}
	return os.Remove(marker) // commit
}

// CheckRestorePending prevents backend startup from writing to an interrupted
// restore. The caller must hold the data directory's writer lock.
func CheckRestorePending(dataDir string) error {
	pending, err := restorePending(dataDir)
	if err != nil {
		return err
	}
	if !pending {
		if _, err := os.Lstat(filepath.Join(dataDir, restoreStagingName)); err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		// Without a marker, either staging never finished or publication
		// committed and only staging cleanup was interrupted.
		if _, err := os.Lstat(filepath.Join(dataDir, DatabaseName)); err == nil || !os.IsNotExist(err) {
			return err
		}
	}
	return fmt.Errorf("restore interrupted in %q; retry the restore before opening Datamancer", dataDir)
}

func restorePending(dataDir string) (bool, error) {
	marker := filepath.Join(dataDir, restoreStagingName, restorePublishMarker)
	_, err := os.Lstat(marker)
	if os.IsNotExist(err) {
		return false, nil
	}
	return err == nil, err
}

// resetRestoreDestination only removes published paths if our marker is still
// present. Rollback removes the database first and keeps the marker until
// both paths are gone, so another interruption can be retried as well.
func resetRestoreDestination(dataDir string) error {
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		return fmt.Errorf("read destination: %w", err)
	}
	pending, err := restorePending(dataDir)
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
		if err := os.Remove(filepath.Join(dataDir, DatabaseName)); err != nil && !os.IsNotExist(err) {
			return err
		}
		if err := os.RemoveAll(filepath.Join(dataDir, "datasets")); err != nil {
			return err
		}
	}
	return os.RemoveAll(filepath.Join(dataDir, restoreStagingName))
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
	if err := os.MkdirAll(filepath.Join(dir, "datasets"), 0700); err != nil {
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
		name := filepath.FromSlash(header.Name)
		valid := name == DatabaseName ||
			(filepath.Dir(name) == "datasets" && strings.HasSuffix(name, ".parquet") && filepath.Base(name) == filepath.Base(header.Name))
		if header.Typeflag != tar.TypeReg || !valid {
			return fmt.Errorf("restore: unexpected archive entry %q", header.Name)
		}
		if err := writeEntry(filepath.Join(dir, name), archive); err != nil {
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

func writeEntry(path string, r io.Reader) error {
	out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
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
	rows, err := db.Query(`SELECT id, json_extract(data, '$.snapshotPath') FROM datasets
		WHERE coalesce(json_extract(data, '$.snapshotPath'), '') != ''`)
	if err != nil {
		return fmt.Errorf("restore: read datasets: %w", err)
	}
	defer rows.Close()
	var missing []string
	for rows.Next() {
		var id, path string
		if err := rows.Scan(&id, &path); err != nil {
			return err
		}
		if filepath.IsAbs(path) {
			continue // outside the data directory; never archived
		}
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(path))); err != nil {
			missing = append(missing, id)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(missing) > 0 {
		return fmt.Errorf("restore: archive is missing %d dataset snapshot(s), e.g. dataset %s", len(missing), missing[0])
	}
	return nil
}
