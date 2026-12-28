package duckdb

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"datamancer/src/backend/domain"
)

// AffectedKindWhitespace and AffectedKindDuplicateRows are the observation
// kinds with a rows view. They are the profile's issue types, so the view and
// the issue cannot disagree about which rows they mean.
const (
	AffectedKindWhitespace    = string(domain.IssueTypeLeadingTrailing)
	AffectedKindDuplicateRows = string(domain.IssueTypeDuplicateRows)
	AffectedKindNull          = string(domain.IssueTypeHighNullRate)
)

// AffectedRowsQuery pages the snapshot rows flagged by one observation. Column
// is required for whitespace and ignored for duplicate rows. Offset and Limit
// are validated here as well as by the caller.
type AffectedRowsQuery struct {
	Kind   string `json:"kind"`
	Column string `json:"column,omitempty"`
	Offset int    `json:"offset"`
	Limit  int    `json:"limit"`
}

// AffectedRowsPage is one page of flagged rows. RowIndexes are zero-based
// snapshot positions, not source-file row numbers. Duplicate groups are
// contiguous, in order of their first row.
type AffectedRowsPage struct {
	Rows       []domain.Row `json:"rows"`
	RowIndexes []int64      `json:"rowIndexes"`
	Total      int64        `json:"total"`
}

// QueryAffectedPage returns one page of the rows flagged by q over the
// immutable snapshot at path. Its total is the count the matching profile
// issue reports: whitespace uses the profiler's Whitespace predicate, and
// duplicate rows counts every member of each group of identical rows.
//
// The total and the page are two statements over the same snapshot, so they
// agree without a cache.
func (s *Store) QueryAffectedPage(ctx context.Context, path string, columns []domain.Column, q AffectedRowsQuery, maxValueBytes int64) (*AffectedRowsPage, error) {
	if q.Offset < 0 || q.Limit <= 0 {
		return nil, fmt.Errorf("duckdb: affected rows page needs offset >= 0 and limit > 0")
	}
	plan, err := planGridQuery(path, columns, GridQuery{})
	if err != nil {
		return nil, err
	}
	var flagged string
	switch q.Kind {
	case AffectedKindWhitespace:
		flagged, err = whitespaceFlagged(plan, columns, q.Column)
	case AffectedKindDuplicateRows:
		flagged = duplicateFlagged(plan, columns)
	case AffectedKindNull:
		flagged, err = nullFlagged(plan, columns, q.Column)
	default:
		err = fmt.Errorf("duckdb: unknown affected rows kind %q", q.Kind)
	}
	if err != nil {
		return nil, err
	}

	page := &AffectedRowsPage{Rows: []domain.Row{}, RowIndexes: []int64{}}
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM ("+flagged+")", path).Scan(&page.Total); err != nil {
		return nil, fmt.Errorf("duckdb: count affected rows: %w", err)
	}
	rank := "SELECT pos FROM (" + flagged + ") ORDER BY ord, pos LIMIT ? OFFSET ?"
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

// nullFlagged selects rows whose column text is NULL, the same count the
// profiler reports as Nulls and as the high_null_rate issue's affectedRows.
func nullFlagged(plan gridPlan, columns []domain.Column, name string) (string, error) {
	target, err := columnNamed(columns, name)
	if err != nil {
		return "", err
	}
	rowCol := quoteIdent(plan.rowColumn)
	return "SELECT " + rowCol + " AS pos, " + rowCol + " AS ord FROM (SELECT " + rowCol + ", " + goTextSQL(target) +
		" AS raw FROM (" + plan.base + ")) WHERE raw IS NULL", nil
}

// columnNamed returns the column called name, or an error naming it.
func columnNamed(columns []domain.Column, name string) (domain.Column, error) {
	for _, column := range columns {
		if column.Name == name {
			return column, nil
		}
	}
	return domain.Column{}, fmt.Errorf("duckdb: unknown column %q", name)
}

// whitespaceFlagged selects rows whose column text differs from its trimmed
// text. NULL cells are never flagged, as in profile.go.
func whitespaceFlagged(plan gridPlan, columns []domain.Column, name string) (string, error) {
	var target *domain.Column
	for i := range columns {
		if columns[i].Name == name {
			target = &columns[i]
			break
		}
	}
	if target == nil {
		return "", fmt.Errorf("duckdb: unknown column %q", name)
	}
	rowCol := quoteIdent(plan.rowColumn)
	return "SELECT " + rowCol + " AS pos, " + rowCol + " AS ord FROM (SELECT " + rowCol + ", " + goTextSQL(*target) +
		" AS raw FROM (" + plan.base + ")) WHERE raw IS NOT NULL AND raw <> " + unicodeTrim("raw"), nil
}

// duplicateFlagged selects every row that has at least one identical twin,
// comparing the same text the profile's duplicate count uses. ord is the
// group's first row, so each group is contiguous and rows keep snapshot order
// within it.
func duplicateFlagged(plan gridPlan, columns []domain.Column) string {
	rowCol := quoteIdent(plan.rowColumn)
	texts := make([]string, len(columns))
	keys := make([]string, len(columns))
	for i, column := range columns {
		texts[i] = goTextSQL(column) + " AS t" + strconv.Itoa(i)
		keys[i] = "t" + strconv.Itoa(i)
	}
	inner := "SELECT " + rowCol
	if len(texts) > 0 {
		inner += ", " + strings.Join(texts, ", ")
	}
	inner += " FROM (" + plan.base + ")"
	over := "()"
	if len(keys) > 0 {
		over = "(PARTITION BY " + strings.Join(keys, ", ") + ")"
	}
	return "SELECT " + rowCol + " AS pos, ord FROM (SELECT " + rowCol + ", min(" + rowCol + ") OVER " + over +
		" AS ord, count(*) OVER " + over + " AS n FROM (" + inner + ")) WHERE n > 1"
}
