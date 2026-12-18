package duckdb

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"datamancer/src/backend/domain"
)

const findingsPageLimit = 1000

// FindingsQuery describes a bounded read of one immutable compare snapshot.
// Key filters are exact and must contain every normalized key column.
type FindingsQuery struct {
	Category    string            `json:"category,omitempty"`
	FieldResult string            `json:"fieldResult,omitempty"`
	Field       string            `json:"field,omitempty"`
	Key         map[string]string `json:"key,omitempty"`
	Offset      int               `json:"offset"`
	Limit       int               `json:"limit"`
}

type FindingsPage struct {
	Rows   []domain.Row `json:"rows"`
	Total  int64        `json:"total"`
	Offset int          `json:"offset"`
	Limit  int          `json:"limit"`
}

var findingsFixedColumns = map[string]bool{
	"category": true, "field_result": true, "expected_raw_key": true, "actual_raw_key": true,
	"field": true, "expected": true, "actual": true, "expected_type": true, "actual_type": true,
	"delta": true, "tolerance": true, "reason": true, "row_count": true,
	"expected_row_ids": true, "actual_row_ids": true,
}

// QueryFindingsPage validates filters from the snapshot schema, binds all
// values, orders by the persisted compare tuple, and bounds materialization.
func (s *Store) QueryFindingsPage(ctx context.Context, path string, q FindingsQuery, maxValueBytes int64) (*FindingsPage, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("findings: snapshot path is required")
	}
	if q.Offset < 0 {
		q.Offset = 0
	}
	if q.Limit <= 0 {
		q.Limit = 100
	}
	if q.Limit > findingsPageLimit {
		return nil, fmt.Errorf("findings: limit must not exceed %d", findingsPageLimit)
	}
	// DESCRIBE is parameterized so the snapshot path is never interpreted as SQL.
	var cols []domain.Column
	rows, err := s.db.QueryContext(ctx, "DESCRIBE SELECT * FROM read_parquet(?)", path)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var name, typ string
		var nullable, key, defaultValue, extra sql.NullString
		if err := rows.Scan(&name, &typ, &nullable, &key, &defaultValue, &extra); err != nil {
			rows.Close()
			return nil, err
		}
		cols = append(cols, domain.Column{Name: name, DBType: typ})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	if len(cols) == 0 {
		return nil, fmt.Errorf("findings: snapshot has no columns")
	}
	available := map[string]bool{}
	var keyCols []string
	for _, c := range cols {
		available[c.Name] = true
		if !findingsFixedColumns[c.Name] {
			keyCols = append(keyCols, c.Name)
		}
	}
	for name := range q.Key {
		if !available[name] || findingsFixedColumns[name] {
			return nil, fmt.Errorf("findings: unknown key column %q", name)
		}
	}
	if len(q.Key) > 0 && len(q.Key) != len(keyCols) {
		return nil, fmt.Errorf("findings: partial composite key filters are not supported")
	}

	where := []string{}
	args := []any{path}
	if q.Category != "" {
		where = append(where, "category = ?")
		args = append(args, q.Category)
	}
	if q.FieldResult != "" {
		where = append(where, "field_result = ?")
		args = append(args, q.FieldResult)
	}
	if q.Field != "" {
		where = append(where, "field = ?")
		args = append(args, q.Field)
	}
	for _, name := range keyCols {
		if value, ok := q.Key[name]; ok {
			where = append(where, quoteIdent(name)+" = ?")
			args = append(args, value)
		}
	}
	base := "read_parquet(?)"
	condition := ""
	if len(where) > 0 {
		condition = " WHERE " + strings.Join(where, " AND ")
	}
	countArgs := append([]any{}, args...)
	var total int64
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM "+base+condition, countArgs...).Scan(&total); err != nil {
		return nil, err
	}
	order := []string{"category"}
	for _, name := range keyCols {
		order = append(order, quoteIdent(name))
	}
	order = append(order, "field", "expected_row_ids", "actual_row_ids")
	query := "SELECT * FROM " + base + condition + " ORDER BY " + strings.Join(order, ", ") + " LIMIT ? OFFSET ?"
	args = append(args, q.Limit, q.Offset)
	rows, err = s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	page, err := scanRows(rows)
	if err != nil {
		return nil, err
	}
	if maxValueBytes > 0 {
		var bytes int64
		for _, row := range page {
			for _, value := range row {
				bytes += int64(len(fmt.Sprint(value)))
			}
		}
		if bytes > maxValueBytes {
			return nil, fmt.Errorf("%w: findings page exceeds %d bytes; request fewer rows", ErrPageTooLarge, maxValueBytes)
		}
	}
	return &FindingsPage{Rows: page, Total: total, Offset: q.Offset, Limit: q.Limit}, nil
}
