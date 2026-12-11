package server

import (
	"context"

	"fmt"

	"refinery/src/backend/domain"
)

// profileDataset profiles every row of the dataset's snapshot in DuckDB,
// without loading rows into Go.
func (s *Server) profileDataset(ctx context.Context, id string) (*domain.Profile, error) {
	meta, err := s.bindingDataset(ctx, id)
	if err != nil {
		return nil, err
	}
	if meta.SnapshotPath == "" || s.duckDB == nil {
		return nil, fmt.Errorf("dataset %q has no snapshot", id)
	}
	return s.duckDB.ProfileSnapshot(ctx, id, meta.SnapshotPath, meta.Columns)
}
