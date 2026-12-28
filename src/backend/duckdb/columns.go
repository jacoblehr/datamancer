package duckdb

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// snapshotColumns returns the column names stored in the snapshot at path.
func (s *Store) snapshotColumns(ctx context.Context, path string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, "DESCRIBE SELECT * FROM read_parquet(?)", path)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		var typ, nullable, key, defaultValue, extra any
		if err := rows.Scan(&name, &typ, &nullable, &key, &defaultValue, &extra); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

// columnAsStored finds a requested column among a snapshot's columns and returns
// the snapshot's own spelling, so SQL is only ever built from names read from
// the data. As in DuckDB, letter case does not matter.
func columnAsStored(columns []string, name string) (string, error) {
	i := slices.IndexFunc(columns, func(c string) bool { return c == name })
	if i < 0 {
		i = slices.IndexFunc(columns, func(c string) bool { return strings.EqualFold(c, name) })
	}
	if i < 0 {
		return "", fmt.Errorf("column %q does not exist", name)
	}
	return columns[i], nil
}
