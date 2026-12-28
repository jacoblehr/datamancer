package duckdb

import (
	"context"
	"fmt"

	"datamancer/src/backend/domain"
)

// AffectedRowsQuery pages the snapshot rows flagged by a whitespace issue on
// one column. Offset and Limit are validated by the caller.
type AffectedRowsQuery struct {
	Column string `json:"column"`
	Offset int    `json:"offset"`
	Limit  int    `json:"limit"`
}

// AffectedRowsPage is one page of flagged rows, in snapshot order. RowIndexes
// are zero-based positions in the snapshot, not source-file row numbers.
type AffectedRowsPage struct {
	Rows       []domain.Row `json:"rows"`
	RowIndexes []int64      `json:"rowIndexes"`
	Total      int64        `json:"total"`
}

// QueryWhitespacePage returns one page of the rows whose column value differs
// from its trimmed value. The predicate is the one profile.go counts as
// Whitespace, so the total equals the leading_trailing_whitespace issue's
// affectedRows for the same snapshot.
//
// The total and the page are two statements over an immutable snapshot, so
// they agree without a cache.
func (s *Store) QueryWhitespacePage(ctx context.Context, path string, columns []domain.Column, q AffectedRowsQuery, maxValueBytes int64) (*AffectedRowsPage, error) {
	var target *domain.Column
	for i := range columns {
		if columns[i].Name == q.Column {
			target = &columns[i]
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("duckdb: unknown column %q", q.Column)
	}
	if q.Offset < 0 || q.Limit <= 0 {
		return nil, fmt.Errorf("duckdb: affected rows page needs offset >= 0 and limit > 0")
	}
	plan, err := planGridQuery(path, columns, GridQuery{})
	if err != nil {
		return nil, err
	}
	// raw is the profile's text for the column; NULL rows are never flagged.
	flagged := "SELECT " + quoteIdent(plan.rowColumn) + " FROM (SELECT " + quoteIdent(plan.rowColumn) +
		", " + goTextSQL(*target) + " AS raw FROM (" + plan.base + ")) WHERE raw IS NOT NULL AND raw <> " + unicodeTrim("raw")

	page := &AffectedRowsPage{Rows: []domain.Row{}, RowIndexes: []int64{}}
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM ("+flagged+")", path).Scan(&page.Total); err != nil {
		return nil, fmt.Errorf("duckdb: count affected rows: %w", err)
	}
	rank := "SELECT " + quoteIdent(plan.rowColumn) + " FROM (" + flagged + ") ORDER BY " + quoteIdent(plan.rowColumn) + " LIMIT ? OFFSET ?"
	if page.RowIndexes, err = queryInt64s(ctx, s.db, rank, path, q.Limit, q.Offset); err != nil {
		return nil, fmt.Errorf("duckdb: page affected rows: %w", err)
	}
	if len(page.RowIndexes) == 0 {
		return page, nil
	}
	if page.Rows, err = s.fetchGridRows(ctx, plan, page.RowIndexes, maxValueBytes); err != nil {
		return nil, err
	}
	return page, nil
}
