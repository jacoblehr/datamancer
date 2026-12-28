package duckdb

import (
	"context"

	"datamancer/src/backend/domain"
)

// previewAssert previews an assert step. Its rows pass through unchanged, so
// before and after are the same first rows; the check result says whether the
// rule holds over the whole input and how many rows fail.
func (s *Store) previewAssert(ctx context.Context, input *domain.Dataset, spec domain.TransformSpec, query string, limit int, maxBytes int64) (*PreviewResult, error) {
	check, err := s.previewCheck(ctx, input, spec, query)
	if err != nil {
		return nil, err
	}
	before, err := s.previewRows(ctx, publicProjection(SnapshotSource(input.SnapshotPath), input.Columns), input.Columns, limit, maxBytes)
	if err != nil {
		return nil, err
	}
	after, err := s.previewRows(ctx, publicProjection(SnapshotSource(input.SnapshotPath), input.Columns), input.Columns, limit, maxBytes)
	if err != nil {
		return nil, err
	}
	before.ID, before.Name, before.Columns = input.ID, input.Name, input.Columns
	after.Name, after.Columns = input.Name, input.Columns
	return &PreviewResult{Before: before, After: after, Summary: domain.DiffSummary{TotalRows: input.RowCount}, Check: check}, nil
}
