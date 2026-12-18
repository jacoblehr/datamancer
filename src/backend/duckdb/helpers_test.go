package duckdb

import (
	"context"
	"fmt"

	"datamancer/src/backend/domain"
)

// Open opens (or creates) the DuckDB database at path, spilling to a private
// directory under the system temporary directory.
func Open(path string) (*Store, error) { return OpenIn(path, "") }

// TransformSQL is the SQL a step compiles to over the snapshot at path.
func TransformSQL(path string, columns []domain.Column, spec domain.TransformSpec, total int64) (string, error) {
	return transformSQL(path, columns, spec, total, false)
}

// LoadRows reads a table (at most previewRows rows when positive).
func (s *Store) LoadRows(ctx context.Context, tableName string, previewRows int) (*domain.RowSet, error) {
	limit := ""
	if previewRows > 0 {
		limit = fmt.Sprintf(" LIMIT %d", previewRows)
	}
	q := fmt.Sprintf(`SELECT * FROM %s%s`, quoteIdent(tableName), limit)
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("duckdb: load rows from %q: %w", tableName, err)
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	found, err := scanRawRows(rows)
	if err != nil {
		return nil, err
	}
	ds := &domain.RowSet{Name: tableName, Rows: found, RowCount: int64(len(found))}
	for _, name := range names {
		ds.Columns = append(ds.Columns, domain.Column{Name: name, Type: domain.ColumnTypeString})
	}
	return ds, nil
}
