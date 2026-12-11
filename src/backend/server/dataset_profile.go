package server

import (
	"context"

	"refinery/src/backend/domain"
	"refinery/src/backend/profiler"
)

// profileDataset profiles every row. Snapshot-backed datasets are profiled in
// DuckDB without loading rows into Go; datasets held as rows are within the
// Go materialization budget by construction.
func (s *Server) profileDataset(ctx context.Context, id string) (*domain.Profile, error) {
	meta, err := s.bindingDataset(ctx, id)
	if err != nil {
		return nil, err
	}
	if meta.SnapshotPath != "" && s.duckDB != nil {
		return s.duckDB.ProfileSnapshot(ctx, id, meta.SnapshotPath, meta.Columns)
	}
	ds, err := s.loadDataset(ctx, id, 0)
	if err != nil {
		return nil, err
	}
	return profiler.Profile(ds), nil
}
