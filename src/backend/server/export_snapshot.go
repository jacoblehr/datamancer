package server

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"refinery/src/backend/domain"
	"refinery/src/backend/exporter"
)

func (s *Server) exportDataset(ctx context.Context, id string, target domain.DatasetSource) error {
	return s.exportSnapshot(ctx, id, target, false)
}

func (s *Server) exportSnapshot(ctx context.Context, id string, target domain.DatasetSource, noReplace bool) error {
	// Keep the snapshot alive while the exporter streams from it.
	s.snapshotWork.RLock()
	defer s.snapshotWork.RUnlock()
	meta, err := s.bindingDataset(ctx, id)
	if err != nil {
		return err
	}
	format := strings.ToLower(filepath.Ext(target.FilePath))
	if target.Type == domain.DatasetSourceParquet {
		format = ".parquet"
	}
	fileTarget := target.Type == domain.DatasetSourceFile || target.Type == domain.DatasetSourceParquet
	if fileTarget {
		// Export must not overwrite this or another dataset's private snapshot.
		private, _ := filepath.Abs(filepath.Dir(s.store.DatasetSnapshotPath(id)))
		dir, err := filepath.Abs(filepath.Dir(target.FilePath))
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
	}
	if meta.SnapshotPath == "" || s.duckDB == nil {
		return fmt.Errorf("dataset %q has no snapshot", id)
	}
	if !fileTarget {
		// Database tables: stream snapshot rows inside one transaction.
		rows, err := s.duckDB.QuerySnapshot(ctx, meta.SnapshotPath)
		if err != nil {
			return err
		}
		defer rows.Close()
		return exporter.ExportSQL(ctx, meta.Columns, rows, target)
	}
	if format != ".csv" && format != ".xlsx" && format != ".parquet" {
		return fmt.Errorf("unsupported export format %q; use .csv, .xlsx or .parquet", format)
	}
	if format == ".xlsx" && meta.RowCount > 1_048_575 {
		return fmt.Errorf("XLSX worksheet row limit exceeded; export CSV or Parquet instead")
	}
	file, err := os.CreateTemp(filepath.Dir(target.FilePath), ".refinery-export-*")
	if err != nil {
		return err
	}
	tmp := file.Name()
	defer os.Remove(tmp)
	defer file.Close()
	if format == ".parquet" {
		if err := file.Close(); err != nil {
			return err
		}
		if err := s.duckDB.CopySnapshot(ctx, meta.SnapshotPath, tmp); err != nil {
			return err
		}
	} else {
		rows, err := s.duckDB.QuerySnapshot(ctx, meta.SnapshotPath)
		if err != nil {
			return err
		}
		err = exporter.StreamRows(ctx, rows, format, file)
		closeErr := rows.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		if err := file.Close(); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if noReplace {
		// Atomically publish without clobbering any existing path, even if it
		// appeared while rendering. Fail closed on filesystems without links.
		if err := os.Link(tmp, target.FilePath); err != nil {
			if errors.Is(err, os.ErrExist) {
				return fmt.Errorf("output already exists at %q; choose a different output path or move the existing file", target.FilePath)
			}
			return fmt.Errorf("cannot publish without replacing output: %w", err)
		}
		return nil
	}
	return os.Rename(tmp, target.FilePath)
}
