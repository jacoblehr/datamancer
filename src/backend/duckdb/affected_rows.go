package duckdb

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/google/uuid"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/profiler"
)

// The observation kinds with a rows view. They are the profile's issue types,
// so the view and the issue cannot disagree about which rows they mean.
const (
	AffectedKindWhitespace    = string(domain.IssueTypeLeadingTrailing)
	AffectedKindDuplicateRows = string(domain.IssueTypeDuplicateRows)
	AffectedKindBlank         = string(domain.IssueTypeBlankValues)
	AffectedKindInvalidEmail  = string(domain.IssueTypeInvalidEmail)
	AffectedKindMixedDates    = string(domain.IssueTypeMixedDateFormats)
	AffectedKindCapitals      = string(domain.IssueTypeInconsistentEnum)
	AffectedKindMixedTypes    = string(domain.IssueTypeMixedTypes)
	AffectedKindOutlier       = string(domain.IssueTypeSuspiciousOutlier)
)

// AffectedKinds lists every kind QueryAffectedPage accepts.
func AffectedKinds() []string {
	return []string{AffectedKindWhitespace, AffectedKindDuplicateRows, AffectedKindBlank,
		AffectedKindInvalidEmail, AffectedKindMixedDates, AffectedKindCapitals, AffectedKindMixedTypes, AffectedKindOutlier}
}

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
// The total and the page are two statements over the same immutable rows, so
// they agree without a cache.
func (s *Store) QueryAffectedPage(ctx context.Context, path string, columns []domain.Column, q AffectedRowsQuery, maxValueBytes int64) (*AffectedRowsPage, error) {
	if q.Offset < 0 || q.Limit <= 0 {
		return nil, fmt.Errorf("duckdb: affected rows page needs offset >= 0 and limit > 0")
	}
	plan, flagged, args, drop, err := s.affectedQuery(ctx, path, columns, q.Kind, q.Column)
	if err != nil {
		return nil, err
	}
	defer drop()

	page := &AffectedRowsPage{Rows: []domain.Row{}, RowIndexes: []int64{}}
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM ("+flagged+")", args...).Scan(&page.Total); err != nil {
		return nil, fmt.Errorf("duckdb: count affected rows: %w", err)
	}
	rank := "SELECT pos FROM (" + flagged + ") ORDER BY ord, pos LIMIT ? OFFSET ?"
	if page.RowIndexes, err = queryInt64s(ctx, s.db, rank, append(args, q.Limit, q.Offset)...); err != nil {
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

// CountAffectedRows counts the rows QueryAffectedPage would list for a kind.
func (s *Store) CountAffectedRows(ctx context.Context, path string, columns []domain.Column, kind, column string) (int64, error) {
	_, flagged, args, drop, err := s.affectedQuery(ctx, path, columns, kind, column)
	if err != nil {
		return 0, err
	}
	defer drop()
	var total int64
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM ("+flagged+")", args...).Scan(&total); err != nil {
		return 0, fmt.Errorf("duckdb: count affected rows: %w", err)
	}
	return total, nil
}

// affectedQuery builds the query selecting the flagged rows as (pos, ord).
// The caller must call drop when done.
func (s *Store) affectedQuery(ctx context.Context, path string, columns []domain.Column, kind, column string) (plan gridPlan, flagged string, args []any, drop func(), err error) {
	drop = func() {}
	plan, err = planGridQuery(path, columns, GridQuery{})
	if err != nil {
		return plan, "", nil, drop, err
	}
	// Number rows as the profile does, not with file_row_number: that scan
	// reads row groups on every thread at once and runs out of memory on wide
	// snapshots that profiled within the same budget.
	plan.base = numberedScan(plan.rowColumn)
	args = []any{path}
	switch kind {
	case AffectedKindWhitespace:
		flagged, err = whitespaceFlagged(plan, columns, column)
	case AffectedKindDuplicateRows:
		var dropTable func()
		if flagged, dropTable, err = s.duplicateFlagged(ctx, plan, columns); err == nil {
			drop = dropTable
			args = nil // the snapshot has already been read
		}
	case AffectedKindBlank:
		flagged, err = blankFlagged(plan, columns, column)
	case AffectedKindInvalidEmail, AffectedKindMixedDates, AffectedKindCapitals, AffectedKindMixedTypes, AffectedKindOutlier:
		var scans int
		flagged, scans, err = valueFlagged(plan, columns, kind, column)
		for range scans - 1 {
			args = append(args, path)
		}
	default:
		err = fmt.Errorf("duckdb: unknown affected rows kind %q", kind)
	}
	return plan, flagged, args, drop, err
}

// valueFlagged selects rows by the classification of one column's trimmed
// text, as profile.go counts them. scans is how often the query reads the
// snapshot, so how many path arguments it takes.
func valueFlagged(plan gridPlan, columns []domain.Column, kind, name string) (query string, scans int, err error) {
	target, err := columnNamed(columns, name)
	if err != nil {
		return "", 0, err
	}
	rowCol := quoteIdent(plan.rowColumn)
	values := "(SELECT pos, raw, val FROM (SELECT pos, raw, " + unicodeTrim("coalesce(raw, '')") + " AS val FROM (SELECT " +
		rowCol + " AS pos, " + goTextSQL(target) + " AS raw FROM (" + plan.base + "))) WHERE val <> '')"
	selected := func(where string) string {
		return "SELECT pos, pos AS ord FROM " + values + " WHERE " + where
	}
	switch kind {
	case AffectedKindInvalidEmail:
		return selected("NOT " + matches("val", profiler.EmailPattern)), 1, nil
	case AffectedKindMixedDates:
		// ISO dates are the expected format; the others are the flagged ones.
		return selected(matches("val", profiler.SlashDate) + " OR " + matches("val", profiler.DashDate)), 1, nil
	case AffectedKindCapitals:
		return selected("lower(val) IN (SELECT lower(val) FROM " + values + " GROUP BY lower(val) HAVING count(DISTINCT raw) > 1)"), 2, nil
	case AffectedKindMixedTypes:
		class := "CASE WHEN " + numberSQL() + " THEN 0 WHEN " + date3SQL() + " THEN 1 WHEN " + boolSQL() + " THEN 2 ELSE 3 END"
		// Rows outside the most common class; ties keep the earlier class.
		return selected(class + " <> (SELECT " + class + " AS c FROM " + values + " GROUP BY c ORDER BY count(*) DESC, c LIMIT 1)"), 2, nil
	default:
		number := "CASE WHEN " + numberSQL() + " THEN TRY_CAST(val AS DOUBLE) END"
		bounds := "(SELECT avg(n) AS mean, stddev_pop(n) AS sd FROM (SELECT " + number + " AS n FROM " + values + "))"
		return "SELECT v.pos, v.pos AS ord FROM " + values + " v, " + bounds +
			" b WHERE b.sd > 0 AND abs(TRY_CAST(v.val AS DOUBLE) - b.mean) > 3 * b.sd AND " +
			strings.ReplaceAll(numberSQL(), "val", "v.val"), 2, nil
	}
}

// blankFlagged selects rows whose column is blank (null, or text matching
// profiler.BlankPattern), the same rows the blank_values issue counts.
func blankFlagged(plan gridPlan, columns []domain.Column, name string) (string, error) {
	target, err := columnNamed(columns, name)
	if err != nil {
		return "", err
	}
	rowCol := quoteIdent(plan.rowColumn)
	return "SELECT " + rowCol + " AS pos, " + rowCol + " AS ord FROM (SELECT " + rowCol + ", " + goTextSQL(target) +
		" AS raw FROM (" + plan.base + ")) WHERE raw IS NULL OR regexp_full_match(raw, " + quoteLiteral(profiler.BlankPattern) + ")", nil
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
//
// The snapshot is read once into a temporary table of each row's position and
// rowDigestSQL, which the returned query groups and joins; call drop when done.
// A window over the rows, or a join that scans them twice, runs out of memory
// on large snapshots.
func (s *Store) duplicateFlagged(ctx context.Context, plan gridPlan, columns []domain.Column) (query string, drop func(), err error) {
	texts := make([]string, len(columns))
	for i, column := range columns {
		texts[i] = goTextSQL(column)
	}
	table := "affected_" + strings.ReplaceAll(uuid.New().String(), "-", "_")
	create := "CREATE TEMP TABLE " + table + " AS SELECT " + quoteIdent(plan.rowColumn) + " AS pos, " +
		rowDigestSQL(texts) + " AS digest FROM (" + plan.base + ")"
	if _, err := s.db.ExecContext(ctx, create, plan.path); err != nil {
		return "", nil, fmt.Errorf("duckdb: find duplicate rows: %w", err)
	}
	drop = func() {
		// Not ctx: a cancelled request must still free the table.
		if _, err := s.db.ExecContext(context.Background(), "DROP TABLE IF EXISTS "+table); err != nil {
			log.Printf("duckdb: drop %s: %v", table, err)
		}
	}
	return "SELECT k.pos, g.ord FROM " + table + " k JOIN (SELECT digest, min(pos) AS ord FROM " + table +
		" GROUP BY digest HAVING count(*) > 1) g ON k.digest = g.digest", drop, nil
}

// rowDigestSQL is a SHA-256 identifying a row by the text of its values. Each
// value is encoded as its length, a colon and the text (NULL as "-"), so
// different rows never share an encoding.
func rowDigestSQL(texts []string) string {
	parts := []string{"''"}
	for _, text := range texts {
		parts = append(parts, "coalesce(length("+text+") || ':' || "+text+", '-')")
	}
	return "sha256(" + strings.Join(parts, " || ") + ")"
}
