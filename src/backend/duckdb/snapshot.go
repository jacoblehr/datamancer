package duckdb

import (
	"context"
	"database/sql"

	"datamancer/src/backend/domain"
)

func (s *Store) CreateViewAs(ctx context.Context, name, query string) error {
	_, err := s.db.ExecContext(ctx, "CREATE OR REPLACE VIEW "+quoteIdent(name)+" AS "+query)
	return err
}

func (s *Store) QuerySnapshot(ctx context.Context, path string) (*sql.Rows, error) {
	return s.db.QueryContext(ctx, "SELECT * FROM read_parquet(?)", path)
}

func (s *Store) LoadSnapshotRows(ctx context.Context, path string, limit int) (*domain.Dataset, error) {
	query := "SELECT * FROM read_parquet(?)"
	args := []any{path}
	if limit > 0 {
		query += " LIMIT ?"
		args = append(args, limit)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanRows(rows, path)
}

func (s *Store) PageSnapshotRows(ctx context.Context, path string, offset, limit int) ([]domain.Row, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT * FROM read_parquet(?) LIMIT ? OFFSET ?", path, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ds, err := scanRows(rows, path)
	if err != nil {
		return nil, err
	}
	return ds.Rows, nil
}

// SnapshotValueBytes estimates encoded cell bytes without transferring the rows
// into Go. Row and cell-count limits separately account for map/object overhead.
func (s *Store) SnapshotValueBytes(ctx context.Context, path string, columns []domain.Column, limit int) (int64, error) {
	return s.snapshotBytes(ctx, path, columns, 0, limit)
}

func (s *Store) SnapshotPageValueBytes(ctx context.Context, path string, columns []domain.Column, offset, limit int) (int64, error) {
	return s.snapshotBytes(ctx, path, columns, offset, limit)
}

func (s *Store) snapshotBytes(ctx context.Context, path string, columns []domain.Column, offset, limit int) (int64, error) {
	rowBytes := rowBytesSQL(columns)
	if rowBytes == "" {
		return 0, nil
	}
	var size int64
	source := "(SELECT * FROM read_parquet(?)"
	args := []any{path}
	if limit > 0 {
		source += " LIMIT ? OFFSET ?"
		args = append(args, limit, offset)
	}
	source += ") sampled"
	err := s.db.QueryRowContext(ctx, "SELECT coalesce(sum("+rowBytes+"), 0)::BIGINT FROM "+source, args...).Scan(&size)
	return size, err
}
