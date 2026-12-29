package server

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/exporter"
)

func (s *Server) exportDataset(ctx context.Context, id string, target domain.DatasetSource) error {
	return s.exportSnapshot(ctx, id, target, false, nil)
}

// exportSnapshot writes a dataset to target. For files, a non-nil commit runs
// after the output is fully rendered and can still refuse to move it into place.
func (s *Server) exportSnapshot(ctx context.Context, id string, target domain.DatasetSource, noReplace bool, commit func() error) error {
	// Keep the snapshot alive while the exporter streams from it.
	s.snapshotWork.RLock()
	defer s.snapshotWork.RUnlock()
	meta, err := s.dataset(id)
	if err != nil {
		return err
	}
	fileTarget := target.Type == domain.DatasetSourceFile || target.Type == domain.DatasetSourceParquet
	if fileTarget {
		if err := s.checkOutsideSnapshots(id, target.FilePath); err != nil {
			return err
		}
	}
	if meta.SnapshotPath == "" {
		return fmt.Errorf("dataset %q has no snapshot", id)
	}
	if !fileTarget {
		mode, err := exporter.ExportMode(target, meta.Columns)
		if err != nil {
			return err
		}
		if mode == domain.ExportModeUpsert {
			// One output row per key, or the upsert would silently keep
			// whichever duplicate came last.
			repeated, rows, example, err := s.duckDB.RepeatedKeys(ctx, meta.SnapshotPath, target.Keys)
			if err != nil {
				return err
			}
			if repeated > 0 {
				return fmt.Errorf("upsert keys %s repeat in the output: %d key value(s) on %d rows (for example %s); remove the duplicates (dedup_rows) or choose keys that identify one row",
					strings.Join(target.Keys, ", "), repeated, rows, example)
			}
		}
		// Database tables: stream snapshot rows inside one transaction.
		rows, err := s.duckDB.QuerySnapshot(ctx, meta.SnapshotPath)
		if err != nil {
			return err
		}
		defer rows.Close()
		return exporter.ExportSQL(ctx, meta.Columns, rows, target)
	}
	format := strings.ToLower(filepath.Ext(target.FilePath))
	if target.Type == domain.DatasetSourceParquet {
		format = ".parquet"
	}
	switch {
	case format != ".csv" && format != ".xlsx" && format != ".parquet":
		return fmt.Errorf("unsupported export format %q; use .csv, .xlsx or .parquet", format)
	case format == ".xlsx" && meta.RowCount > 1_048_575:
		return fmt.Errorf("XLSX worksheet row limit exceeded; export CSV or Parquet instead")
	}
	file, err := os.CreateTemp(filepath.Dir(target.FilePath), ".datamancer-export-*")
	if err != nil {
		return err
	}
	tmp := file.Name()
	defer os.Remove(tmp)
	if err := s.writeExport(ctx, meta.SnapshotPath, format, file); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if commit != nil {
		if err := commit(); err != nil {
			return err
		}
	}
	return publishExport(tmp, target.FilePath, noReplace)
}

// exportFindings renders a findings snapshot with exporter.StreamFindings and
// moves it into place at destination.
func (s *Server) exportFindings(ctx context.Context, findings *domain.Dataset, destination string) error {
	s.snapshotWork.RLock()
	defer s.snapshotWork.RUnlock()
	format := strings.ToLower(filepath.Ext(destination))
	if format == ".ndjson" {
		format = ".json"
	}
	if format != ".csv" && format != ".json" {
		return fmt.Errorf("unsupported findings export format %q; use .csv or .json", filepath.Ext(destination))
	}
	if err := s.checkOutsideSnapshots(findings.ID, destination); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(destination), ".datamancer-export-*")
	if err != nil {
		return err
	}
	tmp := file.Name()
	defer os.Remove(tmp)
	rows, err := s.duckDB.QuerySnapshot(ctx, findings.SnapshotPath)
	if err != nil {
		file.Close() //nolint:errcheck
		return err
	}
	err = errors.Join(exporter.StreamFindings(ctx, rows, format, file), rows.Close(), file.Close())
	if err != nil {
		return err
	}
	return publishExport(tmp, destination, false)
}

const dotDotRefused = "The destination path cannot contain “..”. Choose the folder directly."

// hasDotDot reports a ".." path component. The snapshot guard reads ".." in
// the text, while the write follows a symlink first, so the two can mean
// different folders. Refuse rather than rewrite what the user confirmed.
func hasDotDot(path string) bool {
	return slices.Contains(strings.Split(filepath.ToSlash(path), "/"), "..")
}

// checkOutsideSnapshots refuses export destinations inside the private
// snapshot directory: an export must never overwrite a dataset's snapshot.
func (s *Server) checkOutsideSnapshots(id, destination string) error {
	private, _ := filepath.Abs(filepath.Dir(s.store.DatasetSnapshotPath(id)))
	dir, err := filepath.Abs(filepath.Dir(destination))
	if err != nil {
		return err
	}
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	if resolved, err := filepath.EvalSymlinks(private); err == nil {
		private = resolved
	}
	relative, err := filepath.Rel(private, dir)
	if err != nil {
		return err
	}
	if relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(os.PathSeparator))) {
		return fmt.Errorf("export destination must be outside the private dataset snapshot directory")
	}
	return nil
}

// writeExport renders a snapshot into file (CSV, XLSX or Parquet) and closes it.
func (s *Server) writeExport(ctx context.Context, snapshotPath, format string, file *os.File) error {
	if format == ".parquet" {
		if err := file.Close(); err != nil {
			return err
		}
		return s.duckDB.CopySnapshot(ctx, snapshotPath, file.Name())
	}
	rows, err := s.duckDB.QuerySnapshot(ctx, snapshotPath)
	if err != nil {
		file.Close() //nolint:errcheck
		return err
	}
	err = errors.Join(exporter.StreamRows(ctx, rows, format, file), rows.Close())
	return errors.Join(err, file.Close())
}

// publishExport moves a rendered export into place. With noReplace it links
// atomically without clobbering any existing path, even one that appeared
// while rendering, and fails closed on filesystems without links.
func publishExport(tmp, destination string, noReplace bool) error {
	if !noReplace {
		return os.Rename(tmp, destination)
	}
	if err := os.Link(tmp, destination); err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("output already exists at %q; choose a different output path or move the existing file", destination)
		}
		return fmt.Errorf("cannot publish without replacing output: %w", err)
	}
	return nil
}
