package duckdb

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"datamancer/src/backend/domain"
)

// gridRowColumn carries each row's position in the snapshot through a query.
const gridRowColumn = "__datamancer_row"

// GridFilter keeps rows of one column, matching the grid's filter popup: a
// value list (compared as text, literally; Blank also selects blank cells) and/or a
// condition such as "blank", ">= 10" or a case-insensitive substring.
type GridFilter struct {
	Column    string   `json:"column"`
	Values    []string `json:"values,omitempty"`
	HasValues bool     `json:"hasValues,omitempty"`
	Blank     bool     `json:"blank,omitempty"`
	Condition string   `json:"condition,omitempty"`
}

// GridQuery searches, filters and sorts a whole snapshot for one grid page.
type GridQuery struct {
	Search  string       `json:"search,omitempty"`
	Filters []GridFilter `json:"filters,omitempty"`
	SortCol string       `json:"sortColumn,omitempty"`
	SortDir string       `json:"sortDirection,omitempty"`
	Offset  int          `json:"offset"`
	Limit   int          `json:"limit"`
}

// GridPage is one page of a GridQuery. RowIndexes are the rows' zero-based
// positions in the unfiltered snapshot.
type GridPage struct {
	Rows       []domain.Row `json:"rows"`
	RowIndexes []int64      `json:"rowIndexes"`
	Total      int64        `json:"total"`
}

// gridMatches caches the positions (and sort values) of the last filtered
// query's matches in a temporary table, so paging through them does not
// re-evaluate the filter. Snapshots are immutable, so the key stays valid.
type gridMatches struct {
	key   string
	table string
	total int64
}

// QueryGridPage runs q over the snapshot at path. maxValueBytes (> 0) bounds
// the encoded size of the page before it is read into Go.
//
// A filter is evaluated once per distinct query into a temporary table of
// matching positions; the page is ranked from it and its rows fetched by
// position, which is cheap.
func (s *Store) QueryGridPage(ctx context.Context, path string, columns []domain.Column, q GridQuery, maxValueBytes int64) (*GridPage, error) {
	plan, err := planGridQuery(path, columns, q)
	if err != nil {
		return nil, err
	}
	s.gridMu.Lock()
	defer s.gridMu.Unlock()

	page := &GridPage{Rows: []domain.Row{}, RowIndexes: []int64{}}
	source := "(" + plan.base + ")"
	sourceArgs := []any{path}
	if plan.where == "" {
		if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM read_parquet(?)", path).Scan(&page.Total); err != nil {
			return nil, err
		}
	} else {
		matches, err := s.gridMatchTable(ctx, plan)
		if err != nil {
			return nil, err
		}
		source, sourceArgs, page.Total = matches.table, nil, matches.total
	}

	rank := "SELECT " + quoteIdent(plan.rowColumn) + " FROM " + source + " ORDER BY " + plan.order + " LIMIT ? OFFSET ?"
	if page.RowIndexes, err = queryInt64s(ctx, s.db, rank, append(sourceArgs, q.Limit, q.Offset)...); err != nil {
		return nil, err
	}
	if len(page.RowIndexes) == 0 {
		page.RowIndexes = []int64{} // a file with no rows still sends a list
		return page, nil
	}
	if page.Rows, err = s.fetchGridRows(ctx, plan, page.RowIndexes, maxValueBytes); err != nil {
		return nil, err
	}
	return page, nil
}

// gridMatchTable returns the cached match table for plan, building it if the
// last query was different.
func (s *Store) gridMatchTable(ctx context.Context, plan gridPlan) (gridMatches, error) {
	if s.gridCache.key == plan.key {
		return s.gridCache, nil
	}
	if s.gridCache.table != "" {
		if _, err := s.db.ExecContext(ctx, "DROP TABLE IF EXISTS "+s.gridCache.table); err != nil {
			return gridMatches{}, err
		}
		s.gridCache = gridMatches{}
	}
	s.gridSeq++
	table := quoteIdent(fmt.Sprintf("grid_matches_%d", s.gridSeq))
	keep := quoteIdent(plan.rowColumn)
	if plan.sortCol != "" {
		keep += ", " + quoteIdent(plan.sortCol)
	}
	create := "CREATE TEMP TABLE " + table + " AS SELECT " + keep + " FROM (" + plan.base + ") WHERE " + plan.where
	if _, err := s.db.ExecContext(ctx, create, append([]any{plan.path}, plan.args...)...); err != nil {
		return gridMatches{}, err
	}
	matches := gridMatches{key: plan.key, table: table}
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&matches.total); err != nil {
		s.db.ExecContext(context.WithoutCancel(ctx), "DROP TABLE IF EXISTS "+table) //nolint:errcheck
		return gridMatches{}, err
	}
	s.gridCache = matches
	return matches, nil
}

// fetchGridRows reads the rows at indexes, in that order, after checking
// their encoded size against maxValueBytes.
func (s *Store) fetchGridRows(ctx context.Context, plan gridPlan, indexes []int64, maxValueBytes int64) ([]domain.Row, error) {
	args := []any{plan.path}
	for _, index := range indexes {
		args = append(args, index)
	}
	rowsAt := "FROM (" + plan.base + ") WHERE " + quoteIdent(plan.rowColumn) +
		" IN (" + strings.TrimSuffix(strings.Repeat("?, ", len(indexes)), ", ") + ")"

	if maxValueBytes > 0 && plan.size != "" {
		var size int64
		if err := s.db.QueryRowContext(ctx, "SELECT coalesce(sum("+plan.size+"), 0)::BIGINT "+rowsAt, args...).Scan(&size); err != nil {
			return nil, err
		}
		if size > maxValueBytes {
			return nil, fmt.Errorf("%w: page exceeds %d bytes; request fewer rows", ErrPageTooLarge, maxValueBytes)
		}
	}
	rows, err := s.db.QueryContext(ctx, "SELECT * "+rowsAt, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found, err := scanRows(rows)
	if err != nil {
		return nil, err
	}
	byIndex := make(map[int64]domain.Row, len(found))
	for _, row := range found {
		index, ok := toInt64(row[plan.rowColumn])
		if !ok {
			return nil, fmt.Errorf("duckdb: invalid grid row index in %s", plan.path)
		}
		delete(row, plan.rowColumn)
		byIndex[index] = row
	}
	ordered := make([]domain.Row, 0, len(indexes))
	for _, index := range indexes {
		row, ok := byIndex[index]
		if !ok {
			return nil, fmt.Errorf("duckdb: grid row %d is missing from %s", index, plan.path)
		}
		ordered = append(ordered, row)
	}
	return ordered, nil
}

// gridPlan is a validated GridQuery compiled to SQL fragments.
type gridPlan struct {
	path      string
	rowColumn string // internal row position alias, distinct from user columns
	base      string // scan with rowColumn; one argument, the path
	where     string // "" when the query has no filter
	args      []any  // arguments of where
	order     string // ORDER BY over gridRowColumn and the sort column
	sortCol   string
	size      string // per-row encoded size of every column
	key       string // identifies the match set (path, filter and sort column)
}

var gridConditionOp = regexp.MustCompile(`^(>=|<=|!=|<>|=|>|<)(.*)$`)

func planGridQuery(path string, columns []domain.Column, q GridQuery) (gridPlan, error) {
	types := make(map[string]domain.ColumnType, len(columns))
	usedNames := make(map[string]bool, len(columns))
	for _, c := range columns {
		types[c.Name] = c.Type
		usedNames[strings.ToLower(c.Name)] = true
	}
	rowColumn := gridRowColumn
	for usedNames[rowColumn] {
		rowColumn += "_"
	}
	plan := gridPlan{path: path, rowColumn: rowColumn}

	var where []string
	if needle := strings.ToLower(strings.TrimSpace(q.Search)); needle != "" && len(columns) > 0 {
		terms := make([]string, len(columns))
		for i, c := range columns {
			terms[i] = "contains(lower(" + gridText(c.Name) + "), ?)"
			plan.args = append(plan.args, needle)
		}
		where = append(where, "("+strings.Join(terms, " OR ")+")")
	}
	for _, f := range q.Filters {
		typ, ok := types[f.Column]
		if !ok {
			return gridPlan{}, fmt.Errorf("duckdb: unknown column %q", f.Column)
		}
		if f.HasValues {
			clause, args := gridValueList(f.Column, f.Values, f.Blank)
			where = append(where, clause)
			plan.args = append(plan.args, args...)
		}
		if clause, args := gridCondition(f.Column, typ, f.Condition); clause != "" {
			where = append(where, clause)
			plan.args = append(plan.args, args...)
		}
	}
	plan.where = strings.Join(where, " AND ")

	plan.order = quoteIdent(rowColumn)
	if q.SortCol != "" {
		if _, ok := types[q.SortCol]; !ok {
			return gridPlan{}, fmt.Errorf("duckdb: unknown sort column %q", q.SortCol)
		}
		dir := "ASC NULLS LAST"
		if strings.EqualFold(q.SortDir, "desc") {
			dir = "DESC NULLS FIRST"
		}
		plan.sortCol = q.SortCol
		plan.order = quoteIdent(q.SortCol) + " " + dir + ", " + plan.order
	}

	plan.base = "SELECT * EXCLUDE (file_row_number), file_row_number AS " + quoteIdent(rowColumn) +
		" FROM read_parquet(?, file_row_number = true)"
	if usedNames["file_row_number"] {
		// DuckDB preserves file order for this scan when the snapshot has
		// its own file_row_number column.
		plan.base = numberedScan(rowColumn)
	}
	plan.size = rowBytesSQL(columns)
	// Quote individual arguments. Plain %v joins their text with spaces and
	// can make different value selections share a match table.
	plan.key = fmt.Sprintf("%q\x00%q\x00%#v\x00%q\x00%q", path, plan.where, plan.args, plan.sortCol, plan.base)
	return plan, nil
}

// numberedScan reads the snapshot with each row's zero-based position in
// rowColumn, numbered as the rows stream past.
func numberedScan(rowColumn string) string {
	return "SELECT *, (row_number() OVER () - 1) AS " + quoteIdent(rowColumn) + " FROM read_parquet(?)"
}

// gridText is a column as text, with null as the empty string.
func gridText(col string) string { return "coalesce(CAST(" + quoteIdent(col) + " AS VARCHAR), '')" }

func gridBlank(col string) string { return "(" + gridText(col) + " = '')" }

// gridValueList keeps rows whose text is one of values, plus blank cells when
// blank is set; with neither it keeps nothing. Values are literal, so a cell
// containing any marker text is never confused with a blank.
func gridValueList(col string, values []string, blank bool) (string, []any) {
	var options []string
	var args []any
	for _, v := range values {
		args = append(args, v)
	}
	if len(args) > 0 {
		options = append(options, gridText(col)+" IN ("+strings.TrimSuffix(strings.Repeat("?, ", len(args)), ", ")+")")
	}
	if blank {
		options = append(options, gridBlank(col))
	}
	if len(options) == 0 {
		return "false", nil
	}
	return "(" + strings.Join(options, " OR ") + ")", args
}

// gridCondition compiles a grid condition: "blank", "!=blank", a comparison
// (numeric when both sides are numbers, text otherwise) or a substring.
func gridCondition(col string, typ domain.ColumnType, raw string) (string, []any) {
	condition := strings.TrimSpace(raw)
	if condition == "" {
		return "", nil
	}
	lower := strings.ToLower(condition)
	switch lower {
	case "blank", "=blank":
		return gridBlank(col), nil
	case "!=blank", "<>blank":
		return "NOT " + gridBlank(col), nil
	}
	m := gridConditionOp.FindStringSubmatch(condition)
	if m == nil {
		return "contains(lower(" + gridText(col) + "), ?)", []any{lower}
	}
	op, rhs := m[1], strings.TrimSpace(m[2])
	if op == "<>" {
		op = "!="
	}
	n, err := strconv.ParseFloat(rhs, 64)
	if err != nil || rhs == "" {
		return "(" + gridText(col) + " " + op + " ?)", []any{rhs}
	}
	if typ == domain.ColumnTypeInteger || typ == domain.ColumnTypeFloat {
		// Every value is a number or null, so compare natively; a null is the
		// text '' compared with the (non-empty) right-hand side.
		return fmt.Sprintf("coalesce(%s %s ?, %t)", quoteIdent(col), op, emptyTextCompare(op)), []any{n}
	}
	num := "TRY_CAST(NULLIF(" + gridText(col) + ", '') AS DOUBLE)"
	return "(CASE WHEN " + num + " IS NOT NULL THEN " + num + " " + op + " ? ELSE " + gridText(col) + " " + op + " ? END)", []any{n, rhs}
}

// emptyTextCompare reports whether the empty string compares true to a non-empty rhs.
func emptyTextCompare(op string) bool { return op == "!=" || op == "<" || op == "<=" }

func queryInt64s(ctx context.Context, db *sql.DB, query string, args ...any) ([]int64, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int64{}
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func toInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int32:
		return int64(n), true
	case int:
		return int64(n), true
	case uint64:
		return int64(n), true
	case float64:
		return int64(n), true
	}
	return 0, false
}
