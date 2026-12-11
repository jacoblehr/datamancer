package duckdb

import (
	"context"
	"database/sql"
	"fmt"

	"refinery/src/backend/domain"
)

// InputStats summarizes a snapshot for run-to-run drift checks: row count,
// and per column nulls, distinct count, the value set of low-cardinality
// columns, and numeric mean/standard deviation/range.
func (s *Store) InputStats(ctx context.Context, path string, columns []domain.Column) (*domain.InputStats, error) {
	source := SnapshotSource(path)
	stats := &domain.InputStats{}
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM "+source).Scan(&stats.Rows); err != nil {
		return nil, fmt.Errorf("duckdb: input stats: %w", err)
	}
	for _, column := range columns {
		c := domain.ColumnStats{Name: column.Name, Type: column.Type}
		v := quoteIdent(column.Name)
		// Values are compared trimmed, so stray whitespace in a raw export is
		// not reported as a new category.
		text := "trim(CAST(" + v + " AS VARCHAR))"
		if err := s.db.QueryRowContext(ctx, "SELECT count(*) - count("+v+"), count(DISTINCT "+text+") FROM "+source).Scan(&c.Nulls, &c.Distinct); err != nil {
			return nil, fmt.Errorf("duckdb: input stats %q: %w", column.Name, err)
		}
		// A category set: few values that repeat (at most half as many distinct
		// values as rows). Identifier-like columns never qualify, so new IDs
		// or names are not reported as new categories.
		if c.Distinct <= domain.EnumValueLimit && c.Distinct*2 <= stats.Rows-c.Nulls {
			values, err := s.strings(ctx, "SELECT DISTINCT "+text+" AS value FROM "+source+" WHERE "+v+" IS NOT NULL ORDER BY value")
			if err != nil {
				return nil, err
			}
			c.Values = append([]string{}, values...)
		}
		if column.Type == domain.ColumnTypeInteger || column.Type == domain.ColumnTypeFloat {
			d := "CAST(" + v + " AS DOUBLE)"
			var mean, sd, min, max sql.NullFloat64
			if err := s.db.QueryRowContext(ctx, "SELECT avg("+d+"), stddev_pop("+d+"), min("+d+"), max("+d+") FROM "+source+" WHERE isfinite("+d+")").
				Scan(&mean, &sd, &min, &max); err != nil {
				return nil, fmt.Errorf("duckdb: input stats %q: %w", column.Name, err)
			}
			if mean.Valid {
				c.Mean, c.StdDev, c.Min, c.Max = ptr(mean.Float64), ptr(sd.Float64), ptr(min.Float64), ptr(max.Float64)
			}
		}
		stats.Columns = append(stats.Columns, c)
	}
	return stats, nil
}

// NullCounts returns a snapshot's row count and each column's null count in
// one scan.
func (s *Store) NullCounts(ctx context.Context, path string, columns []domain.Column) (int64, map[string]int64, error) {
	query := "SELECT count(*)"
	for _, column := range columns {
		query += ", count(*) - count(" + quoteIdent(column.Name) + ")"
	}
	values := make([]any, len(columns)+1)
	var rows int64
	nulls := make([]int64, len(columns))
	values[0] = &rows
	for i := range columns {
		values[i+1] = &nulls[i]
	}
	if err := s.db.QueryRowContext(ctx, query+" FROM "+SnapshotSource(path)).Scan(values...); err != nil {
		return 0, nil, fmt.Errorf("duckdb: null counts: %w", err)
	}
	counts := make(map[string]int64, len(columns))
	for i, column := range columns {
		counts[column.Name] = nulls[i]
	}
	return rows, counts, nil
}

func ptr(f float64) *float64 { return &f }
