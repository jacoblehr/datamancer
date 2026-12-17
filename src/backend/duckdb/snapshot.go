package duckdb

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strconv"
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

// QuerySnapshotOrdinals loads raw rows by their persisted import ordinals. The
// ordinal is selected only as an internal lookup key and is removed before the
// rows leave this package.
func (s *Store) QuerySnapshotOrdinals(ctx context.Context, path string, ordinals []int64, maxRows int, maxValueBytes int64) (map[int64]domain.Row, int64, error) {
	if strings.TrimSpace(path) == "" {
		return nil, 0, fmt.Errorf("snapshot: path is required")
	}
	if len(ordinals) == 0 {
		return map[int64]domain.Row{}, 0, nil
	}
	columns, err := s.describeRaw(ctx, SnapshotSource(path))
	if err != nil {
		return nil, 0, err
	}
	physical := make([]domain.Column, len(columns))
	for i, column := range columns {
		physical[i] = domain.Column{Name: column}
	}
	public := filterPublicColumns(physical)
	if len(public) == 0 {
		return nil, 0, fmt.Errorf("snapshot: no public columns")
	}
	selected := make([]string, len(public)+1)
	for i, column := range public {
		selected[i] = quoteIdent(column.Name)
	}
	selected[len(public)] = "CAST(" + quoteIdent(SourceOrdinalColumn) + " AS VARCHAR) AS " + quoteIdent(SourceOrdinalColumn)
	marks := make([]string, len(ordinals))
	args := make([]any, 0, len(ordinals)+1)
	args = append(args, path)
	for i, ordinal := range ordinals {
		marks[i] = "?"
		args = append(args, ordinal)
	}
	condition := quoteIdent(SourceOrdinalColumn) + " IN (" + strings.Join(marks, ", ") + ")"
	var total int64
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM read_parquet(?) WHERE "+condition, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	query := "SELECT " + strings.Join(selected, ", ") + " FROM read_parquet(?) WHERE " + condition + " ORDER BY " + quoteIdent(SourceOrdinalColumn)
	queryArgs := append([]any(nil), args...)
	if maxRows > 0 {
		query += " LIMIT ?"
		queryArgs = append(queryArgs, maxRows)
	}
	rows, err := s.db.QueryContext(ctx, query, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	result, err := scanRows(rows, path)
	if err != nil {
		return nil, 0, err
	}
	out := make(map[int64]domain.Row, len(result.Rows))
	var bytes int64
	for _, row := range result.Rows {
		raw, ok := row[SourceOrdinalColumn]
		if !ok {
			return nil, 0, fmt.Errorf("snapshot: ordinal column missing from lookup")
		}
		text := fmt.Sprint(raw)
		ordinal, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			return nil, 0, fmt.Errorf("snapshot: invalid source ordinal %q", text)
		}
		delete(row, SourceOrdinalColumn)
		for _, value := range row {
			bytes += int64(len(fmt.Sprint(value)))
		}
		out[ordinal] = row
	}
	if maxValueBytes > 0 && bytes > maxValueBytes {
		return nil, 0, fmt.Errorf("%w: source rows exceed %d bytes; request fewer rows", ErrPageTooLarge, maxValueBytes)
	}
	return out, total, nil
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
