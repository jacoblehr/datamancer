package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"refinery/src/backend/domain"
	"refinery/src/backend/duckdb"
	"refinery/src/backend/importer"
	"refinery/src/backend/store"
	"refinery/src/backend/transform"
)

const (
	maxGoRows        = importer.RowLimit
	maxGoCells       = importer.CellLimit
	maxGoValueBytes  = importer.ValueByteLimit
	operationTimeout = 2 * time.Minute
)

var errMaterializationLimit = errors.New("Go materialization limit exceeded")
var errDatasetExecution = errors.New("dataset execution failed")

func materializationShape(ds *domain.Dataset, limit int) error {
	if len(ds.Columns) > importer.ColumnLimit {
		return fmt.Errorf("%w: more than 1024 columns", errMaterializationLimit)
	}
	rows := ds.RowCount
	if limit > 0 && rows > int64(limit) {
		rows = int64(limit)
	}
	if rows > maxGoRows || (len(ds.Columns) > 0 && rows > maxGoCells/int64(len(ds.Columns))) {
		return fmt.Errorf("%w: %d rows / %d columns; use disk-backed transforms or a smaller input", errMaterializationLimit, rows, len(ds.Columns))
	}
	return nil
}

func materializedBytes(rows []domain.Row) error {
	var size int
	for _, row := range rows {
		encoded, err := json.Marshal(row)
		if err != nil {
			return err
		}
		size += len(encoded)
		if size > maxGoValueBytes {
			return fmt.Errorf("%w: more than 16 MiB of row values", errMaterializationLimit)
		}
	}
	return nil
}

// sqlDataset publishes a fresh immutable snapshot, never a dependency on an
// evictable view. DuckDB owns all intermediate execution and spill memory.
func (s *Server) sqlDataset(ctx context.Context, input *domain.Dataset, query string) (result *domain.Dataset, err error) {
	defer func() {
		if err != nil {
			err = fmt.Errorf("%w: %w", errDatasetExecution, err)
		}
	}()
	id := uuid.New().String()
	view := "result_" + strings.ReplaceAll(id, "-", "_")
	if err := s.duckDB.CreateViewAs(ctx, view, query); err != nil {
		return nil, err
	}
	defer s.duckDB.DropView(context.Background(), view)
	out := &domain.Dataset{ID: id, Name: input.Name, SourceID: input.ID, ProjectID: input.ProjectID, CreatedAt: time.Now()}
	published := false
	defer func() {
		if !published && out.SnapshotPath != "" {
			_ = os.Remove(out.SnapshotPath)
		}
	}()
	if err := s.captureSnapshot(ctx, out, view); err != nil {
		return nil, err
	}
	out.Columns, err = s.duckDB.DescribeTable(ctx, view)
	if err != nil {
		return nil, err
	}
	out.RowCount, err = s.duckDB.RowCount(ctx, view)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := s.persistDataset(out); err != nil {
		return nil, err
	}
	s.cacheDataset(out)
	published = true
	return out, nil
}

func (s *Server) applyDatasetTransform(ctx context.Context, input *domain.Dataset, spec domain.TransformSpec) (*domain.Dataset, error) {
	if input.SnapshotPath != "" && s.duckDB != nil {
		query, err := duckdb.TransformSQL(input.SnapshotPath, input.Columns, spec, input.RowCount)
		if err == nil && (spec.Op == domain.OpLowerCase || spec.Op == domain.OpUpperCase) {
			columns := spec.Columns
			if len(columns) == 0 {
				columns = []string{spec.Column}
			}
			nonASCII, probeErr := s.duckDB.HasNonASCII(ctx, input.SnapshotPath, columns)
			if probeErr != nil {
				return nil, probeErr
			}
			if nonASCII {
				err = duckdb.ErrUnsupportedTransform
			}
		}
		if err == nil {
			return s.sqlDataset(ctx, input, query)
		}
		if !errors.Is(err, duckdb.ErrUnsupportedTransform) {
			return nil, err
		}
	}
	loaded, err := s.loadDataset(ctx, input.ID, 0)
	if err != nil {
		return nil, err
	}
	out, err := transform.Apply(loaded, spec)
	if err != nil {
		return nil, err
	}
	if err := materializationShape(out, 0); err != nil {
		return nil, err
	}
	if err := materializedBytes(out.Rows); err != nil {
		return nil, err
	}
	out.ProjectID = input.ProjectID
	return out, nil
}

func (s *Server) runInputMetadata(ctx context.Context, input string) (*domain.Dataset, error) {
	if _, ok := s.getDatasetSummary(input); ok {
		return s.bindingDataset(ctx, input)
	}
	if _, _, err := s.store.DatasetMetadata(input); err == nil {
		return s.bindingDataset(ctx, input)
	} else if !errors.Is(err, store.ErrDatasetNotFound) {
		return nil, err
	}
	ds, err := s.importDataset(ctx, domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: input}, "")
	if err != nil {
		return nil, err
	}
	meta := datasetSummary(ds)
	return &meta, nil
}
