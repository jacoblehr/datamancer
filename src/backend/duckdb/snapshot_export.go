package duckdb

import "context"

// CopySnapshot keeps Parquet-to-Parquet exports entirely inside DuckDB.
func (s *Store) CopySnapshot(ctx context.Context, source, destination string) error {
	selectQuery, err := s.publicSnapshotQuery(ctx, source)
	if err != nil {
		return err
	}
	query := "COPY (" + selectQuery + ") TO " + quoteLiteral(destination) + " (FORMAT PARQUET)"
	_, err = s.db.ExecContext(ctx, query)
	return err
}
