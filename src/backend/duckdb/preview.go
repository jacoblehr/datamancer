package duckdb

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"datamancer/src/backend/domain"
)

// PreviewResult is a transform preview: the first rows of the input and of the
// real result, and a summary computed over the whole dataset. Removed samples
// the input rows a dedup, filter or slice leaves out; it is absent otherwise.
type PreviewResult struct {
	Before  *domain.RowSet     `json:"before"`
	After   *domain.RowSet     `json:"after"`
	Removed *domain.RowSet     `json:"removed,omitempty"`
	Summary domain.DiffSummary `json:"summary"`
}

// rowAligned reports whether output row i is input row i transformed: true
// for cell operations and derived columns, false for row operations.
func rowAligned(op domain.TransformOp) bool {
	switch op {
	case domain.OpFilterRows, domain.OpDedupRows, domain.OpSortRows, domain.OpSliceRows, domain.OpSQL,
		domain.OpSelectColumns, domain.OpRenameColumns, domain.OpAggregate, domain.OpJoin:
		return false
	}
	return true
}

// keepsColumns reports whether op only drops rows, leaving each kept row as it was.
func keepsColumns(op domain.TransformOp) bool {
	return op == domain.OpDedupRows || op == domain.OpFilterRows || op == domain.OpSliceRows
}

// Preview runs spec over the whole snapshot as a view (nothing is written) and
// returns the first limit rows of the input and of the result. Order-sensitive
// operations (sort, filter, dedup) therefore preview their actual first rows,
// not a transform of the input's first rows. Pages larger than maxBytes of
// cell text are refused with ErrPageTooLarge.
func (s *Store) Preview(ctx context.Context, input *domain.Dataset, spec domain.TransformSpec, resolve DatasetResolver, limit int, maxBytes int64) (*PreviewResult, error) {
	query, cleanup, err := s.TransformRelation(ctx, input, spec, resolve)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	view := "preview_" + strings.ReplaceAll(uuid.New().String(), "-", "_")
	if err := s.CreateViewAs(ctx, view, query); err != nil {
		return nil, fmt.Errorf("transform: %w", err)
	}
	defer s.DropView(context.Background(), view) //nolint:errcheck
	afterColumns, err := s.DescribeTable(ctx, view)
	if err != nil {
		return nil, err
	}
	publicAfterColumns := filterPublicColumns(afterColumns)
	afterTotal, err := s.RowCount(ctx, view)
	if err != nil {
		return nil, err
	}
	before, err := s.previewRows(ctx, publicProjection(SnapshotSource(input.SnapshotPath), input.Columns), input.Columns, limit, maxBytes)
	if err != nil {
		return nil, err
	}
	after, err := s.previewRows(ctx, publicProjection(quoteIdent(view), afterColumns), publicAfterColumns, limit, maxBytes)
	if err != nil {
		return nil, err
	}
	before.ID, before.Name, before.Columns = input.ID, input.Name, input.Columns
	after.Name, after.Columns = input.Name, publicAfterColumns

	summary := domain.DiffSummary{TotalRows: input.RowCount}
	if spec.Op == domain.OpJoin {
		// A join can drop rows and repeat others at once, so the net row count
		// hides both: count the input rows the join drops.
		dropped, err := s.droppedByJoin(ctx, input, spec, resolve)
		if err != nil {
			return nil, err
		}
		summary.RemovedRows = dropped
		summary.AddedRows = afterTotal - (input.RowCount - dropped)
	} else if afterTotal < input.RowCount {
		summary.RemovedRows = input.RowCount - afterTotal
	} else {
		summary.AddedRows = afterTotal - input.RowCount
	}
	if rowAligned(spec.Op) && afterTotal == input.RowCount {
		if summary.ChangedRows, summary.ColumnDiffs, err = s.alignedChanges(ctx, input, view, publicAfterColumns); err != nil {
			return nil, err
		}
	}
	var removed *domain.RowSet
	if keepsColumns(spec.Op) && summary.RemovedRows > 0 {
		// Matching whole rows as a multiset finds them wherever they were.
		left := publicProjection(SnapshotSource(input.SnapshotPath), input.Columns) + " EXCEPT ALL " + publicProjection(quoteIdent(view), afterColumns)
		if removed, err = s.previewRows(ctx, left, input.Columns, limit, maxBytes); err != nil {
			return nil, err
		}
		removed.Columns = publicAfterColumns
	}
	return &PreviewResult{Before: before, After: after, Removed: removed, Summary: summary}, nil
}

// droppedByJoin counts the input rows a join leaves out: for an inner join,
// those with no matching reference row (a null key never matches).
func (s *Store) droppedByJoin(ctx context.Context, input *domain.Dataset, spec domain.TransformSpec, resolve DatasetResolver) (int64, error) {
	join, err := parseJoin(spec)
	if err != nil || join.how != "INNER" {
		return 0, err
	}
	id, _ := spec.Params["dataset"].(string)
	right, err := resolve(id)
	if err != nil {
		return 0, fmt.Errorf("join: %w", err)
	}
	leftColumns, err := s.snapshotColumns(ctx, input.SnapshotPath)
	if err != nil {
		return 0, fmt.Errorf("join: %w", err)
	}
	rightColumns, err := s.snapshotColumns(ctx, right.SnapshotPath)
	if err != nil {
		return 0, fmt.Errorf("join: %w", err)
	}
	conditions := make([]string, len(join.keys))
	for i, k := range join.keys {
		l, err := columnAsStored(leftColumns, k)
		if err != nil {
			return 0, fmt.Errorf("join: %w", err)
		}
		r, err := columnAsStored(rightColumns, k)
		if err != nil {
			return 0, fmt.Errorf("join: %w", err)
		}
		conditions[i] = "l." + quoteIdent(l) + " = r." + quoteIdent(r)
	}
	var dropped int64
	err = s.db.QueryRowContext(ctx, "SELECT count(*) FROM (SELECT * FROM "+SnapshotSource(input.SnapshotPath)+") l WHERE NOT EXISTS (SELECT 1 FROM (SELECT * FROM "+
		SnapshotSource(right.SnapshotPath)+") r WHERE "+strings.Join(conditions, " AND ")+")").Scan(&dropped)
	if err != nil {
		return 0, fmt.Errorf("join: count unmatched rows: %w", err)
	}
	return dropped, nil
}

// ErrPageTooLarge means a preview or grid page exceeds its byte budget.
var ErrPageTooLarge = fmt.Errorf("page exceeds its cell-value budget")

// rowBytesSQL is a row's encoded cell size: every column as UTF-8 text, null
// as empty. Page budgets sum it before rows are read into Go. It is "" when
// there are no columns.
func rowBytesSQL(columns []domain.Column) string {
	terms := make([]string, len(columns))
	for i, c := range columns {
		terms[i] = "octet_length(encode(coalesce(CAST(" + quoteIdent(c.Name) + " AS VARCHAR), '')))::BIGINT"
	}
	return strings.Join(terms, "+")
}

func (s *Store) previewRows(ctx context.Context, source string, columns []domain.Column, limit int, maxBytes int64) (*domain.RowSet, error) {
	page := fmt.Sprintf("(%s LIMIT %d)", source, limit)
	if rowBytes := rowBytesSQL(columns); rowBytes != "" {
		var size int64
		if err := s.db.QueryRowContext(ctx, "SELECT coalesce(sum("+rowBytes+"), 0)::BIGINT FROM "+page).Scan(&size); err != nil {
			return nil, err
		}
		if size > maxBytes {
			return nil, ErrPageTooLarge
		}
	}
	rows, err := s.db.QueryContext(ctx, "SELECT * FROM "+page)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found, err := scanRows(rows)
	if err != nil {
		return nil, err
	}
	if found == nil {
		found = []domain.Row{}
	}
	return &domain.RowSet{Rows: found, RowCount: int64(len(found))}, nil
}

// alignedChanges compares input and output row by row (same order and count):
// a row changed if any kept column's text differs or a new column has a
// non-empty value. Column diffs cover changed and added columns.
func (s *Store) alignedChanges(ctx context.Context, input *domain.Dataset, view string, after []domain.Column) (int64, []domain.ColumnDiff, error) {
	all := append(append([]domain.Column{}, input.Columns...), after...)
	index := quoteIdent(internalName(all, "__datamancer_row"))
	beforeTypes := map[string]domain.ColumnType{}
	for _, c := range input.Columns {
		beforeTypes[c.Name] = c.Type
	}
	text := func(side, column string) string { return "CAST(" + side + "." + quoteIdent(column) + " AS VARCHAR)" }
	var conditions, changedSQL []string
	for _, c := range after {
		if _, kept := beforeTypes[c.Name]; kept {
			conditions = append(conditions, text("b", c.Name)+" IS DISTINCT FROM "+text("a", c.Name))
		} else {
			conditions = append(conditions, "coalesce("+text("a", c.Name)+", '') <> ''")
		}
		changedSQL = append(changedSQL, "bool_or("+conditions[len(conditions)-1]+")")
	}
	if len(conditions) == 0 {
		return 0, nil, nil
	}
	joined := "(SELECT row_number() OVER () AS " + index + ", * FROM " + SnapshotSource(input.SnapshotPath) + ") b JOIN " +
		"(SELECT row_number() OVER () AS " + index + ", * FROM " + quoteIdent(view) + ") a USING (" + index + ")"
	results := make([]any, len(after)+1)
	targets := make([]any, len(results))
	for i := range results {
		targets[i] = &results[i]
	}
	query := "SELECT count(*) FILTER (WHERE " + strings.Join(conditions, " OR ") + "), " + strings.Join(changedSQL, ", ") + " FROM " + joined
	if err := s.db.QueryRowContext(ctx, query).Scan(targets...); err != nil {
		return 0, nil, err
	}
	changed, _ := results[0].(int64)
	var diffs []domain.ColumnDiff
	for i, c := range after {
		if touched, _ := results[i+1].(bool); !touched {
			continue
		}
		diff := domain.ColumnDiff{Name: c.Name, TypeBefore: beforeTypes[c.Name], TypeAfter: c.Type}
		if _, kept := beforeTypes[c.Name]; kept {
			if err := s.db.QueryRowContext(ctx, "SELECT count(*) - count("+quoteIdent(c.Name)+"), count(DISTINCT "+quoteIdent(c.Name)+") FROM "+SnapshotSource(input.SnapshotPath)).
				Scan(&diff.NullsBefore, &diff.UniquesBefore); err != nil {
				return 0, nil, err
			}
		}
		if err := s.db.QueryRowContext(ctx, "SELECT count(*) - count("+quoteIdent(c.Name)+"), count(DISTINCT "+quoteIdent(c.Name)+") FROM "+quoteIdent(view)).
			Scan(&diff.NullsAfter, &diff.UniquesAfter); err != nil {
			return 0, nil, err
		}
		diffs = append(diffs, diff)
	}
	return changed, diffs, nil
}
