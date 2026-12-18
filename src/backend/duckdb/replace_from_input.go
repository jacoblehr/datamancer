package duckdb

import (
	"context"
	"fmt"
	"strings"

	"datamancer/src/backend/domain"
)

// Matches the Unicode White_Space set (including tabs and non-breaking spaces).
// It is only used to reject blank keys, never to normalize the match key.
const blankReplacementKey = `^[\x{0009}-\x{000D}\x{0020}\x{0085}\x{00A0}\x{1680}\x{2000}-\x{200A}\x{2028}\x{2029}\x{202F}\x{205F}\x{3000}]*$`

// ReplacementRelation validates the entire replacement input against the immutable
// sources before returning any result relation. Changed is the full-snapshot
// count of values actually replaced (including null -> text, excluding no-ops).
func (s *Store) ReplacementRelation(ctx context.Context, main, ref *domain.Dataset, spec domain.TransformSpec) (query string, changed int64, err error) {
	c, err := domain.ParseReplacementSpec(spec)
	if err != nil {
		return "", 0, err
	}
	if main.SnapshotPath == "" || ref == nil || ref.SnapshotPath == "" {
		return "", 0, fmt.Errorf("replace_from_input: both input snapshots are required")
	}
	for _, check := range []struct {
		ds           *domain.Dataset
		column, role string
	}{{main, c.Key, "main key"}, {ref, c.Key, "replacement key"}, {main, c.Target, "target"}, {ref, c.Value, "replacement"}} {
		if !textColumn(check.ds.Columns, check.column) {
			return "", 0, fmt.Errorf("replace_from_input: %s column %q must exist and be text", check.role, check.column)
		}
	}
	if changed, err = s.validateReplacementRows(ctx, main.SnapshotPath, ref.SnapshotPath, c); err != nil {
		return "", 0, err
	}
	return replacementResultSQL(main, ref, c), changed, nil
}

func textColumn(cols []domain.Column, name string) bool {
	for _, col := range cols {
		if col.Name == name {
			return col.Type == domain.ColumnTypeString
		}
	}
	return false
}

func (s *Store) validateReplacementRows(ctx context.Context, main, ref string, c domain.ReplacementSpec) (int64, error) {
	key, value, target := quoteIdent(c.Key), quoteIdent(c.Value), quoteIdent(c.Target)
	// BLOB equality compares the exact UTF-8 bytes regardless of text collation.
	query := fmt.Sprintf(`WITH fix AS (
		SELECT encode(%[1]s) AS k, any_value(encode(%[2]s)) AS replacement, count(*) AS n,
			count(*) FILTER (WHERE %[1]s IS NULL OR regexp_full_match(%[1]s, %[3]s)) AS blank,
			count(*) FILTER (WHERE %[2]s IS NULL) AS nulls
		FROM %[4]s GROUP BY 1
	), targets AS (
		SELECT fix.k, count(*) AS n, any_value(encode(m.%[5]s)) AS old
		FROM %[6]s m JOIN fix ON encode(m.%[1]s) = fix.k GROUP BY 1
	)
	SELECT coalesce(sum(fix.blank), 0), count(*) FILTER (WHERE fix.n > 1 AND fix.blank = 0),
		coalesce(sum(fix.nulls), 0), count(*) FILTER (WHERE targets.n IS NULL AND fix.blank = 0),
		count(*) FILTER (WHERE targets.n > 1 AND fix.blank = 0),
		count(*) FILTER (WHERE targets.n = 1 AND targets.old IS DISTINCT FROM fix.replacement)
	FROM fix LEFT JOIN targets USING (k)`, key, value, quoteLiteral(blankReplacementKey), SnapshotSource(ref), target, SnapshotSource(main))
	var blank, duplicates, nulls, missing, multiple, changed int64
	if err := s.db.QueryRowContext(ctx, query).Scan(&blank, &duplicates, &nulls, &missing, &multiple, &changed); err != nil {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		return 0, fmt.Errorf("replace_from_input: could not validate the snapshots")
	}
	if blank+duplicates+nulls+missing+multiple != 0 {
		return 0, fmt.Errorf("replace_from_input: invalid replacement rows (%d blank or null key rows, %d duplicate keys, %d null replacement rows, %d keys with no match, %d keys with multiple matches)", blank, duplicates, nulls, missing, multiple)
	}
	return changed, nil
}

func replacementResultSQL(main, ref *domain.Dataset, c domain.ReplacementSpec) string {
	pos := quoteIdent(internalName(main.Columns, "__datamancer_position"))
	key, value := quoteIdent(c.Key), quoteIdent(c.Value)
	columns := make([]string, 0, len(main.Columns))
	for _, column := range main.Columns {
		name := quoteIdent(column.Name)
		if column.Name == c.Target {
			columns = append(columns, "CASE WHEN r."+key+" IS NOT NULL THEN r."+value+" ELSE m."+name+" END AS "+name)
		} else {
			columns = append(columns, "m."+name)
		}
	}
	return "SELECT " + strings.Join(columns, ", ") + " FROM (SELECT *, row_number() OVER () AS " + pos +
		" FROM " + SnapshotSource(main.SnapshotPath) + ") m LEFT JOIN " + SnapshotSource(ref.SnapshotPath) +
		" r ON encode(m." + key + ") = encode(r." + key + ") ORDER BY m." + pos
}
