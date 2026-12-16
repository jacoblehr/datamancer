package duckdb

import (
	"context"
	"database/sql"
	"slices"
	"strings"

	"datamancer/src/backend/domain"
)

func (s *Store) CreateViewAs(ctx context.Context, name, query string) error {
	_, err := s.db.ExecContext(ctx, "CREATE OR REPLACE VIEW "+quoteIdent(name)+" AS "+query)
	return err
}

func filterPublicColumns(columns []domain.Column) []domain.Column {
	return slices.DeleteFunc(append([]domain.Column(nil), columns...), func(column domain.Column) bool {
		return column.Name == SourceOrdinalColumn
	})
}

func publicProjection(source string, columns []domain.Column) string {
	public := filterPublicColumns(columns)
	if len(public) == 0 {
		return "SELECT FROM " + source
	}
	quoted := make([]string, len(public))
	for i, column := range public {
		quoted[i] = quoteIdent(column.Name)
	}
	return "SELECT " + strings.Join(quoted, ", ") + " FROM " + source
}

func (s *Store) publicSnapshotQuery(ctx context.Context, path string) (string, error) {
	columns, err := s.describeRaw(ctx, SnapshotSource(path))
	if err != nil {
		return "", err
	}
	physical := make([]domain.Column, len(columns))
	for i, column := range columns {
		physical[i] = domain.Column{Name: column}
	}
	return publicProjection(SnapshotSource(path), physical), nil
}

func (s *Store) QuerySnapshot(ctx context.Context, path string) (*sql.Rows, error) {
	query, err := s.publicSnapshotQuery(ctx, path)
	if err != nil {
		return nil, err
	}
	return s.db.QueryContext(ctx, query)
}

func (s *Store) LoadSnapshotRows(ctx context.Context, path string, limit int) (*domain.Dataset, error) {
	query, err := s.publicSnapshotQuery(ctx, path)
	if err != nil {
		return nil, err
	}
	args := []any{}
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
	query, err := s.publicSnapshotQuery(ctx, path)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, query+" LIMIT ? OFFSET ?", limit, offset)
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
