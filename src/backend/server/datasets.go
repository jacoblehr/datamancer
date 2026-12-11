package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"refinery/src/backend/domain"
	"refinery/src/backend/duckdb"
	"refinery/src/backend/importer"
	"refinery/src/backend/store"
)

// importDataset captures every import as an immutable Parquet snapshot before
// exposing it: CSV and Parquet are read by DuckDB directly; XLSX, JSON and SQL
// sources are streamed into DuckDB (snapshotStream).
func (s *Server) importDataset(ctx context.Context, source domain.DatasetSource, projectID string) (*domain.Dataset, error) {
	ext := strings.ToLower(filepath.Ext(source.FilePath))
	csv := source.Type == domain.DatasetSourceFile && ext == ".csv"
	parquet := source.Type == domain.DatasetSourceParquet || (source.Type == domain.DatasetSourceFile && ext == ".parquet")
	if (csv || parquet) && s.duckDB != nil {
		ds := &domain.Dataset{
			ID: uuid.New().String(), Name: filepath.Base(source.FilePath),
			Source: source, ProjectID: projectID, CreatedAt: time.Now(),
		}
		view := "import_" + strings.ReplaceAll(ds.ID, "-", "_")
		var importErr error
		if parquet {
			importErr = s.duckDB.OpenParquetView(ctx, source.FilePath, view)
		} else {
			importErr = s.duckDB.ImportCSV(ctx, source.FilePath, view)
		}
		if importErr != nil {
			return nil, importErr
		}
		keep := false
		defer func() {
			if !keep {
				_ = s.duckDB.DropView(context.Background(), view)
				if ds.SnapshotPath != "" {
					_ = os.Remove(ds.SnapshotPath)
				}
			}
		}()
		if err := s.captureSnapshot(ctx, ds, view); err != nil {
			return nil, err
		}
		var err error
		ds.Columns, err = s.duckDB.DescribeTable(ctx, view)
		if err != nil {
			return nil, err
		}
		ds.RowCount, err = s.duckDB.RowCount(ctx, view)
		if err != nil {
			return nil, err
		}
		if err := s.persistDataset(ds); err != nil {
			_ = os.Remove(ds.SnapshotPath)
			return nil, err
		}
		s.cacheDataset(ds)
		s.csvTableMu.Lock()
		s.csvTables[ds.ID] = view
		s.csvTableMu.Unlock()
		keep = true
		return ds, nil
	}

	stream, err := importer.OpenStream(ctx, source)
	if err != nil {
		return nil, err
	}
	defer stream.Close()
	ds := &domain.Dataset{
		ID: uuid.New().String(), Name: stream.Name, Source: source,
		ProjectID: projectID, Meta: stream.Meta, CreatedAt: time.Now(),
	}
	if err := s.snapshotStream(ctx, ds, stream); err != nil {
		return nil, err
	}
	return ds, nil
}

// snapshotStream stages streamed rows in DuckDB, infers column types over all
// values, captures a Parquet snapshot and publishes ds. Rows are never
// collected in Go.
func (s *Server) snapshotStream(ctx context.Context, ds *domain.Dataset, source duckdb.RowSource) error {
	if s.duckDB == nil {
		return fmt.Errorf("DuckDB is required to import %q", ds.Name)
	}
	staged := "stage_" + strings.ReplaceAll(ds.ID, "-", "_")
	view := "import_" + strings.ReplaceAll(ds.ID, "-", "_")
	defer s.duckDB.DropTable(context.Background(), staged) //nolint:errcheck
	if err := s.duckDB.StageRows(ctx, staged, source); err != nil {
		return err
	}
	projection, err := s.duckDB.TypedProjection(ctx, staged)
	if err != nil {
		return err
	}
	if err := s.duckDB.CreateViewAs(ctx, view, projection); err != nil {
		return err
	}
	published := false
	defer func() {
		if !published {
			_ = s.duckDB.DropView(context.Background(), view)
			if ds.SnapshotPath != "" {
				_ = os.Remove(ds.SnapshotPath)
			}
		}
	}()
	// Re-points view at the snapshot, so the staging table can be dropped.
	if err := s.captureSnapshot(ctx, ds, view); err != nil {
		return err
	}
	if ds.Columns, err = s.duckDB.DescribeTable(ctx, view); err != nil {
		return err
	}
	if ds.RowCount, err = s.duckDB.RowCount(ctx, view); err != nil {
		return err
	}
	ds.Rows = nil
	if err := s.persistDataset(ds); err != nil {
		return err
	}
	s.cacheDataset(ds)
	s.csvTableMu.Lock()
	s.csvTables[ds.ID] = view
	s.csvTableMu.Unlock()
	published = true
	return nil
}

func (s *Server) captureSnapshot(ctx context.Context, ds *domain.Dataset, view string) error {
	path := s.store.DatasetSnapshotPath(ds.ID)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("create dataset snapshot directory: %w", err)
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".snapshot-*.parquet")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	defer os.Remove(tmp)
	if err := s.duckDB.SnapshotParquet(ctx, view, tmp); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	if err := s.duckDB.OpenParquetView(ctx, path, view); err != nil {
		_ = os.Remove(path)
		return err
	}
	ds.SnapshotPath = path
	return nil
}

// loadDataset is the common row-access boundary for Go operations. A positive
// limit reads only a preview from DuckDB. Zero means all rows, which currently
// materializes the dataset in Go memory (never in the frontend).
// Always return a private copy so previews and transforms cannot mutate inputs.
func (s *Server) loadDataset(ctx context.Context, id string, limit int) (*domain.Dataset, error) {
	if _, ok := s.getDataset(id); !ok {
		if err := s.restoreDataset(ctx, id); err != nil {
			return nil, err
		}
	}
	s.datasetMu.RLock()
	cached, ok := s.datasets[id]
	if !ok {
		s.datasetMu.RUnlock()
		return nil, fmt.Errorf("%w: %q", store.ErrDatasetNotFound, id)
	}
	ds := datasetSummary(cached)
	if err := materializationShape(&ds, limit); err != nil {
		s.datasetMu.RUnlock()
		return nil, err
	}
	rows := cached.Rows
	if limit > 0 && len(rows) > limit {
		rows = rows[:limit]
	}
	if err := materializedBytes(rows); err != nil {
		s.datasetMu.RUnlock()
		return nil, err
	}
	ds.Rows = copyRows(rows)
	s.datasetMu.RUnlock()

	if ds.SnapshotPath != "" && s.duckDB != nil {
		size, err := s.duckDB.SnapshotValueBytes(ctx, ds.SnapshotPath, ds.Columns, limit)
		if err != nil {
			return nil, err
		}
		if size > maxGoValueBytes {
			return nil, fmt.Errorf("%w: more than 16 MiB of cell values", errMaterializationLimit)
		}
		loaded, err := s.duckDB.LoadSnapshotRows(ctx, ds.SnapshotPath, limit)
		if err != nil {
			return nil, err
		}
		ds.Rows = loaded.Rows
		if err := materializedBytes(ds.Rows); err != nil {
			return nil, err
		}
	}
	if limit > 0 {
		ds.RowCount = int64(len(ds.Rows))
	} else if int64(len(ds.Rows)) != ds.RowCount {
		return nil, fmt.Errorf("dataset %q: expected %d rows, loaded %d", id, ds.RowCount, len(ds.Rows))
	}
	return &ds, nil
}

// persistDataset must succeed before a commit or run is reported as successful.
func (s *Server) persistDataset(ds *domain.Dataset) error {
	if s.store == nil { // Lightweight in-memory servers used by unit tests.
		return nil
	}
	if len(ds.Columns) > maxColumns {
		return fmt.Errorf("%w: more than 1024 columns", errMaterializationLimit)
	}
	if ds.SnapshotPath == "" && int64(len(ds.Rows)) != ds.RowCount {
		return fmt.Errorf("refusing to persist incomplete dataset %q", ds.ID)
	}
	if ds.SnapshotPath == "" {
		if err := materializationShape(ds, 0); err != nil {
			return err
		}
		if err := materializedBytes(ds.Rows); err != nil {
			return err
		}
	}
	return s.store.SaveDataset(ds)
}

func (s *Server) datasetError(w http.ResponseWriter, err error) {
	if errors.Is(err, errMaterializationLimit) {
		writeError(w, http.StatusRequestEntityTooLarge, err.Error())
		return
	}
	if errors.Is(err, context.DeadlineExceeded) {
		writeError(w, http.StatusGatewayTimeout, "operation exceeded its time budget")
		return
	}
	if errors.Is(err, context.Canceled) {
		writeError(w, http.StatusRequestTimeout, "operation cancelled")
		return
	}
	if errors.Is(err, store.ErrDatasetNotFound) {
		writeError(w, http.StatusNotFound, "dataset not found")
		return
	}
	s.internalError(w, err)
}
