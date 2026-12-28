package duckdb

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"datamancer/src/backend/domain"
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
	var query strings.Builder
	query.WriteString("SELECT count(*)")
	for _, column := range columns {
		query.WriteString(", count(*) - count(" + quoteIdent(column.Name) + ")")
	}
	values := make([]any, len(columns)+1)
	var rows int64
	nulls := make([]int64, len(columns))
	values[0] = &rows
	for i := range columns {
		values[i+1] = &nulls[i]
	}
	if err := s.db.QueryRowContext(ctx, query.String()+" FROM "+SnapshotSource(path)).Scan(values...); err != nil {
		return 0, nil, fmt.Errorf("duckdb: null counts: %w", err)
	}
	counts := make(map[string]int64, len(columns))
	for i, column := range columns {
		counts[column.Name] = nulls[i]
	}
	return rows, counts, nil
}

func ptr(f float64) *float64 { return &f }

// ColumnPair names a column before a row-preserving step and the column that
// holds its result after it.
type ColumnPair struct{ Before, After string }

// EmptiedByRow counts, per pair, rows whose value was present before a
// row-preserving step and is null after it, matching rows by position. Unlike
// a difference of null counts, a step that fills some values and empties
// others cannot hide the emptied ones. Both snapshots must have the same rows
// in the same order.
func (s *Store) EmptiedByRow(ctx context.Context, beforePath, afterPath string, pairs []ColumnPair) (map[string]int64, error) {
	return s.emptiedByRow(ctx, beforePath, afterPath, pairs, "")
}

// ContentEmptiedByRow is EmptiedByRow without the rows whose value was only
// whitespace, which had nothing to lose.
func (s *Store) ContentEmptiedByRow(ctx context.Context, beforePath, afterPath string, pairs []ColumnPair) (map[string]int64, error) {
	return s.emptiedByRow(ctx, beforePath, afterPath, pairs, `\S`)
}

func (s *Store) emptiedByRow(ctx context.Context, beforePath, afterPath string, pairs []ColumnPair, content string) (map[string]int64, error) {
	if len(pairs) == 0 {
		return map[string]int64{}, nil
	}
	const position = "file_row_number"
	beforeColumns, err := s.snapshotColumns(ctx, beforePath)
	if err != nil {
		return nil, fmt.Errorf("duckdb: emptied values: %w", err)
	}
	afterColumns, err := s.snapshotColumns(ctx, afterPath)
	if err != nil {
		return nil, fmt.Errorf("duckdb: emptied values: %w", err)
	}
	before := make([]string, len(pairs))
	after := make([]string, len(pairs))
	counts := make([]string, len(pairs))
	for i, p := range pairs {
		b, a := fmt.Sprintf("b%d", i), fmt.Sprintf("a%d", i)
		beforeName, err := columnAsStored(beforeColumns, p.Before)
		if err != nil {
			return nil, fmt.Errorf("duckdb: emptied values: %w", err)
		}
		afterName, err := columnAsStored(afterColumns, p.After)
		if err != nil {
			return nil, fmt.Errorf("duckdb: emptied values: %w", err)
		}
		before[i] = quoteIdent(beforeName) + " AS " + b
		after[i] = quoteIdent(afterName) + " AS " + a
		present := "b." + b + " IS NOT NULL"
		if content != "" {
			present += " AND regexp_matches(CAST(b." + b + " AS VARCHAR), " + quoteLiteral(content) + ")"
		}
		counts[i] = "count(*) FILTER (WHERE " + present + " AND a." + a + " IS NULL)"
	}
	query := "SELECT " + strings.Join(counts, ", ") +
		" FROM (SELECT " + position + ", " + strings.Join(before, ", ") + " FROM read_parquet(" + quoteLiteral(beforePath) + ", file_row_number = true)) b" +
		" JOIN (SELECT " + position + ", " + strings.Join(after, ", ") + " FROM read_parquet(" + quoteLiteral(afterPath) + ", file_row_number = true)) a" +
		" USING (" + position + ")"
	values := make([]int64, len(pairs))
	pointers := make([]any, len(pairs))
	for i := range values {
		pointers[i] = &values[i]
	}
	if err := s.db.QueryRowContext(ctx, query).Scan(pointers...); err != nil {
		return nil, fmt.Errorf("duckdb: emptied values: %w", err)
	}
	result := make(map[string]int64, len(pairs))
	for i, p := range pairs {
		result[p.After] += values[i]
	}
	return result, nil
}

// EmptiedFromSources counts rows where a newly derived column is null although
// every column its expression reads had content, matching rows by position:
// the expression lost what was there, rather than passing on a blank.
func (s *Store) EmptiedFromSources(ctx context.Context, beforePath, afterPath string, sources []string, output string) (int64, error) {
	selected := make([]string, len(sources))
	filled := make([]string, len(sources))
	for i, name := range sources {
		alias := fmt.Sprintf("s%d", i)
		selected[i] = quoteIdent(name) + " AS " + alias
		filled[i] = "trim(CAST(b." + alias + " AS VARCHAR)) <> ''"
	}
	query := "SELECT count(*) FROM (SELECT file_row_number, " + strings.Join(selected, ", ") +
		" FROM read_parquet(" + quoteLiteral(beforePath) + ", file_row_number = true)) b" +
		" JOIN (SELECT file_row_number, " + quoteIdent(output) + " AS out FROM read_parquet(" + quoteLiteral(afterPath) + ", file_row_number = true)) a" +
		" USING (file_row_number) WHERE a.out IS NULL AND " + strings.Join(filled, " AND ")
	var n int64
	if err := s.db.QueryRowContext(ctx, query).Scan(&n); err != nil {
		return 0, fmt.Errorf("duckdb: emptied values: %w", err)
	}
	return n, nil
}
