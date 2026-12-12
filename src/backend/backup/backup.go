// Package backup archives and restores a Refinery data directory.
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
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"refinery/src/backend/datalock"
)

// DatabaseName is the metadata database's name inside an archive.
const DatabaseName = "refinery.db"

// Create writes a backup of a live data directory to dest. db is an open
// connection to the metadata database at dbPath.
func Create(ctx context.Context, db *sql.DB, dataDir, dest string) error {
	tmpDir, err := os.MkdirTemp(filepath.Dir(dest), ".refinery-backup-*")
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

// Restore extracts an archive into dataDir, which must not exist or contain
// anything other than the writer lock file. It refuses to run alongside a
// backend using the same data directory.
func Restore(archivePath, dataDir string) error {
	lock, err := datalock.Acquire(dataDir)
	if err != nil {
		return fmt.Errorf("restore: %w", err)
	}
	defer lock.Close()
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		return fmt.Errorf("restore: read destination: %w", err)
	}
	for _, entry := range entries {
		if entry.Name() != datalock.FileName {
			return fmt.Errorf("restore: %s is not empty; restore into a new directory", dataDir)
		}
	}
	file, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer file.Close()
	gz, err := gzip.NewReader(file)
	if err != nil {
		return fmt.Errorf("restore: %w", err)
	}
	archive := tar.NewReader(gz)
	if err := os.MkdirAll(filepath.Join(dataDir, "datasets"), 0700); err != nil {
		return err
	}
	sawDatabase := false
	for {
		header, err := archive.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("restore: %w", err)
		}
		name := filepath.FromSlash(header.Name)
		valid := name == DatabaseName ||
			(filepath.Dir(name) == "datasets" && strings.HasSuffix(name, ".parquet") && filepath.Base(name) == filepath.Base(header.Name))
		if header.Typeflag != tar.TypeReg || !valid {
			return fmt.Errorf("restore: unexpected archive entry %q", header.Name)
		}
		out, err := os.OpenFile(filepath.Join(dataDir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, archive); err != nil {
			out.Close()
			return err
		}
		if err := out.Close(); err != nil {
			return err
		}
		sawDatabase = sawDatabase || name == DatabaseName
	}
	if !sawDatabase {
		return fmt.Errorf("restore: archive has no %s", DatabaseName)
	}
	return nil
}
