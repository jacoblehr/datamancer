package duckdb

import "context"

// CopySnapshot keeps Parquet-to-Parquet exports entirely inside DuckDB.
func (s *Store) CopySnapshot(ctx context.Context, source, destination string) error {
	query := "COPY (SELECT * FROM " + SnapshotSource(source) + ") TO " + quoteLiteral(destination) + " (FORMAT PARQUET)"
	_, err := s.db.ExecContext(ctx, query)
	return err
}
