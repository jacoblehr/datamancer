package server

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/duckdb"
	"datamancer/src/backend/importer"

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
			Meta: map[string]string{domain.MetaSourceOrdinal: "true", domain.MetaTemporalVersion: domain.TemporalVersion},
		}
		view := "import_" + strings.ReplaceAll(ds.ID, "-", "_")
		var importErr error
		if parquet {
			importErr = s.duckDB.OpenParquetView(ctx, source.FilePath, view)
		} else {
			importErr = s.duckDB.ImportCSVWithProvenance(ctx, source.FilePath, view, ds.Meta)
		}
		if importErr != nil {
			return nil, importErr
		}
		defer s.duckDB.DropView(context.Background(), view) //nolint:errcheck
		if parquet {
			columns, err := s.duckDB.DescribeTable(ctx, view)
			if err != nil {
				return nil, err
			}
			for _, column := range columns {
				if domain.IsTimestamp(column.DBType) {
					kind := domain.TimestampNaive
					if domain.IsZonedTimestamp(column.DBType) {
						kind = domain.TimestampZoned
					}
					ds.Meta[domain.MetaTemporal+column.Name] = kind
				}
			}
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
	meta := map[string]string{domain.MetaSourceOrdinal: "true"}
	maps.Copy(meta, stream.Meta)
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
	if ds.Meta == nil {
		ds.Meta = map[string]string{}
	}
	ds.Meta[domain.MetaTemporalVersion] = domain.TemporalVersion
	projection, err := s.duckDB.TypedProjectionWithProvenance(ctx, staged, ds.Meta)
	if err != nil {
		return err
	}
	// A database driver can render a zone-less value as UTC, so what the source
	// stored outranks what the staged text shows.
	if declared, ok := source.(interface{ TimestampKinds() map[string]string }); ok {
		for column, kind := range declared.TimestampKinds() {
			if kind == "" {
				delete(ds.Meta, domain.MetaTemporal+column)
			} else {
				ds.Meta[domain.MetaTemporal+column] = kind
			}
		}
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
		ds.Meta[domain.MetaSourceOrdinal] = "true"
	} else if ds.Meta != nil {
		delete(ds.Meta, domain.MetaSourceOrdinal)
	}
	ds.Columns = slices.DeleteFunc(ds.Columns, func(c domain.Column) bool { return c.Name == duckdb.SourceOrdinalColumn })
	// A projected-away or rewritten timestamp must not leave a stale label.
	timestamps := make(map[string]bool)
	for _, column := range ds.Columns {
		if domain.IsTimestamp(column.DBType) {
			timestamps[column.Name] = true
		}
	}
	maps.DeleteFunc(ds.Meta, func(key, _ string) bool {
		name, temporal := strings.CutPrefix(key, domain.MetaTemporal)
		return temporal && !timestamps[name]
	})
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

// persistDataset saves a dataset's metadata. It must succeed
// before a commit or run is reported as successful.
func (s *Server) persistDataset(ds *domain.Dataset) error {
	if ds.SnapshotPath == "" {
		return fmt.Errorf("refusing to persist dataset %q without a snapshot", ds.ID)
	}
	if len(ds.Columns) > maxColumns {
		return fmt.Errorf("%w: more than %d columns", errResultTooLarge, maxColumns)
	}
	if err := s.store.SaveDataset(ds); err != nil {
		return err
	}
	return nil
}
