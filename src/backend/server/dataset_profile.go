package server

import (
	"context"
	"errors"

	"refinery/src/backend/domain"
	"refinery/src/backend/profiler"
)

// Large profiles are explicitly labeled samples, never full-file statistics.
// The first-N preview is intentionally not a statistical representative sample.
func (s *Server) profileDataset(ctx context.Context, id string) (*domain.Profile, error) {
	meta, err := s.bindingDataset(ctx, id)
	if err != nil {
		return nil, err
	}
	limit := 0
	if materializationShape(meta, 0) != nil {
		limit = 1000
	}
	if len(meta.Columns) > 0 && limit > maxGoCells/len(meta.Columns) {
		limit = maxGoCells / len(meta.Columns)
	}
	if limit == 0 && materializationShape(meta, 0) != nil {
		return nil, errMaterializationLimit
	}
	ds, err := s.loadDataset(ctx, id, limit)
	if errors.Is(err, errMaterializationLimit) && limit == 0 {
		limit = 1000
		if len(meta.Columns) > 0 && limit > maxGoCells/len(meta.Columns) {
			limit = maxGoCells / len(meta.Columns)
		}
		if limit == 0 {
			return nil, errMaterializationLimit
		}
		ds, err = s.loadDataset(ctx, id, limit)
	}
	if err != nil {
		return nil, err
	}
	profile := profiler.Profile(ds)
	profile.TotalRows = meta.RowCount
	profile.SampleRows = ds.RowCount
	profile.Sampled = ds.RowCount < meta.RowCount
	return profile, nil
}
