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
	s.snapshotWork.RLock()
	defer s.snapshotWork.RUnlock()
	return s.importDatasetLocked(ctx, source, projectID)
}

// importDatasetLocked requires at least a read lock on snapshotWork.
func (s *Server) importDatasetLocked(ctx context.Context, source domain.DatasetSource, projectID string) (*domain.Dataset, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ext := strings.ToLower(filepath.Ext(source.FilePath))
	csv := source.Type == domain.DatasetSourceFile && ext == ".csv" && source.Import == nil
	parquet := source.Type == domain.DatasetSourceParquet || (source.Type == domain.DatasetSourceFile && ext == ".parquet")
	if csv || parquet {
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
		defer s.duckDB.DropView(context.Background(), view) //nolint:errcheck
		keep := false
		defer func() {
			if !keep && ds.SnapshotPath != "" {
				_ = os.Remove(ds.SnapshotPath)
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
			return nil, err
		}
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
	defer s.duckDB.DropView(context.Background(), view) //nolint:errcheck
	published := false
	defer func() {
		if !published && ds.SnapshotPath != "" {
			_ = os.Remove(ds.SnapshotPath)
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

// loadDataset reads the first limit rows of a dataset's snapshot into Go, for
// previews. Reads are bounded: limit must be positive, and the shape and value
// budgets reject oversized pages before they are loaded.
func (s *Server) loadDataset(ctx context.Context, id string, limit int) (*domain.Dataset, error) {
	if limit <= 0 {
		return nil, fmt.Errorf("loadDataset requires a positive row limit")
	}
	meta, err := s.bindingDataset(ctx, id)
	if err != nil {
		return nil, err
	}
	ds := datasetSummary(meta)
	if err := materializationShape(&ds, limit); err != nil {
		return nil, err
	}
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
	ds.RowCount = int64(len(ds.Rows))
	return &ds, nil
}

// persistDataset saves a dataset's metadata and caches it. It must succeed
// before a commit or run is reported as successful.
func (s *Server) persistDataset(ds *domain.Dataset) error {
	if ds.SnapshotPath == "" {
		return fmt.Errorf("refusing to persist dataset %q without a snapshot", ds.ID)
	}
	if len(ds.Columns) > maxColumns {
		return fmt.Errorf("%w: more than 1024 columns", errMaterializationLimit)
	}
	if err := s.store.SaveDataset(ds); err != nil {
		return err
	}
	s.cacheDataset(ds)
	return nil
}

// queryError reports a failed preview or grid query over a snapshot: an
// oversized page is 413, cancellation and time-outs map like other dataset
// errors, and anything else (an invalid step, an unknown column) is 400.
func (s *Server) queryError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, duckdb.ErrPageTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "page exceeds 16 MiB of cell values; request fewer rows")
	case errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded):
		s.datasetError(w, err)
	default:
		writeError(w, http.StatusBadRequest, err.Error())
	}
}

// stepError reports a failed step application: engine failures, limits and
// cancellation map like other dataset errors; anything else is a problem with
// the step itself (400).
func (s *Server) stepError(w http.ResponseWriter, err error) {
	if errors.Is(err, errDatasetExecution) || errors.Is(err, errMaterializationLimit) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		s.datasetError(w, err)
		return
	}
	writeError(w, http.StatusBadRequest, err.Error())
}

func (s *Server) datasetError(w http.ResponseWriter, err error) {
	if errors.Is(err, errSnapshotBusy) {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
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
