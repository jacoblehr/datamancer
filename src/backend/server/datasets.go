package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/duckdb"
	"datamancer/src/backend/importer"
	"datamancer/src/backend/store"
	"github.com/google/uuid"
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
			Meta: map[string]string{"sourceOrdinal": "true"},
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
		for column, kind := range s.duckDB.TemporalProvenance(ctx, view) {
			ds.Meta["temporal:"+column] = kind
		}
		// Add the immutable source ordinal before capture. It is retained in the
		// Parquet snapshot for compare lineage but hidden from the public schema.
		ordinalView := view + "_ordinal"
		if err := s.duckDB.CreateViewAs(ctx, ordinalView, `SELECT *, row_number() OVER () - 1 AS `+duckdb.QuoteIdentifierForInternal(duckdb.SourceOrdinalColumn)+` FROM `+duckdb.QuoteIdentifierForInternal(view)); err != nil {
			return nil, err
		}
		defer s.duckDB.DropView(context.Background(), ordinalView) //nolint:errcheck
		if err := s.publishDatasetSnapshot(ctx, ds, ordinalView); err != nil {
			return nil, err
		}
		return ds, nil
	}

	stream, err := importer.OpenStream(ctx, source)
	if err != nil {
		return nil, err
	}
	defer stream.Close()
	meta := map[string]string{"sourceOrdinal": "true"}
	for key, value := range stream.Meta {
		meta[key] = value
	}
	ds := &domain.Dataset{
		ID: uuid.New().String(), Name: stream.Name, Source: source,
		ProjectID: projectID, Meta: meta, CreatedAt: time.Now(),
	}
	if err := s.snapshotStream(ctx, ds, stream); err != nil {
		return nil, err
	}
	return ds, nil
}

// snapshotStream stages streamed rows and infers column types in DuckDB
// before publishing the snapshot. Rows are never collected in Go.
func (s *Server) snapshotStream(ctx context.Context, ds *domain.Dataset, source duckdb.RowSource) error {
	suffix := strings.ReplaceAll(ds.ID, "-", "_")
	staged, view := "stage_"+suffix, "import_"+suffix
	defer s.duckDB.DropTable(context.Background(), staged) //nolint:errcheck
	if err := s.duckDB.StageRows(ctx, staged, source); err != nil {
		return err
	}
	for column, kind := range s.duckDB.TemporalProvenance(ctx, staged) {
		if ds.Meta == nil {
			ds.Meta = map[string]string{}
		}
		ds.Meta["temporal:"+column] = kind
	}
	projection, err := s.duckDB.TypedProjection(ctx, staged)
	if err != nil {
		return err
	}
	typedView := view + "_typed"
	if err := s.duckDB.CreateViewAs(ctx, typedView, projection); err != nil {
		return err
	}
	defer s.duckDB.DropView(context.Background(), typedView) //nolint:errcheck
	if err := s.duckDB.CreateViewAs(ctx, view, `SELECT *, row_number() OVER () - 1 AS `+duckdb.QuoteIdentifierForInternal(duckdb.SourceOrdinalColumn)+` FROM `+duckdb.QuoteIdentifierForInternal(typedView)); err != nil {
		return err
	}
	defer s.duckDB.DropView(context.Background(), view) //nolint:errcheck
	return s.publishDatasetSnapshot(ctx, ds, view)
}

// publishDatasetSnapshot captures a view as Parquet, then reads and persists
// metadata from that snapshot. The caller owns the view's lifetime.
func (s *Server) publishDatasetSnapshot(ctx context.Context, ds *domain.Dataset, view string) error {
	if err := s.captureSnapshot(ctx, ds, view); err != nil {
		return err
	}
	published := false
	defer func() {
		if !published {
			_ = os.Remove(ds.SnapshotPath)
		}
	}()
	var err error
	if ds.Columns, err = s.duckDB.DescribeTable(ctx, view); err != nil {
		return err
	}
	// The source ordinal is physical lineage, not a user-facing field.
	hasOrdinal := slices.ContainsFunc(ds.Columns, func(c domain.Column) bool { return c.Name == duckdb.SourceOrdinalColumn })
	if ds.Meta == nil && hasOrdinal {
		ds.Meta = map[string]string{}
	}
	if hasOrdinal {
		ds.Meta["sourceOrdinal"] = "true"
	} else if ds.Meta != nil {
		delete(ds.Meta, "sourceOrdinal")
	}
	ds.Columns = slices.DeleteFunc(ds.Columns, func(c domain.Column) bool { return c.Name == duckdb.SourceOrdinalColumn })
	if ds.RowCount, err = s.duckDB.RowCount(ctx, view); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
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
