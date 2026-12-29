package duckdb

import (
	"context"
	"fmt"
	"strings"

	"datamancer/src/backend/domain"
)

// combineSQL builds join and union queries between two snapshots.
//
// join: every input column, then the reference's non-key columns (renamed
// with a "_right" suffix when a name is already taken). Keys match with SQL
// equality, so null keys never match. Input row order is kept; an input row
// matching several reference rows appears once per match, in reference order;
// that only happens with params.matches "many" (checkJoinReference rejects a
// reference that repeats a key otherwise). "left" keeps unmatched input rows
// with nulls.
//
// union: input rows, then reference rows, with columns matched by name
// (UNION ALL BY NAME); a column missing on one side is null there.
func combineSQL(left, right *domain.Dataset, spec domain.TransformSpec) (string, error) {
	all := append(append([]domain.Column{}, left.Columns...), right.Columns...)
	li, ri := quoteIdent(internalName(all, "__datamancer_left")), quoteIdent(internalName(all, "__datamancer_right"))
	lsrc, rsrc := SnapshotSource(left.SnapshotPath), SnapshotSource(right.SnapshotPath)
	if spec.Op == domain.OpUnion {
		// A union has no single source identity to preserve. Always project the
		// public columns explicitly: metadata may be stale or absent, while the
		// physical snapshot may still contain the reserved lineage column.
		lsrc = "(" + publicProjection(lsrc, left.Columns) + ")"
		rsrc = "(" + publicProjection(rsrc, right.Columns) + ")"
		side := quoteIdent(internalName(all, "__datamancer_side"))
		return "SELECT * EXCLUDE (" + side + ", " + li + ") FROM (" +
			"SELECT *, 0 AS " + side + ", row_number() OVER () AS " + li + " FROM " + lsrc +
			" UNION ALL BY NAME " +
			"SELECT *, 1 AS " + side + ", row_number() OVER () AS " + li + " FROM " + rsrc +
			") ORDER BY " + side + ", " + li, nil
	}

	join, err := parseJoin(spec)
	if err != nil {
		return "", err
	}
	has := func(columns []domain.Column, name string) bool {

		for _, c := range columns {
			if c.Name == name {
				return true
			}
		}
		return false
	}
	isKey := map[string]bool{}
	var conditions []string
	for _, k := range join.keys {
		if !has(left.Columns, k) || !has(right.Columns, k) {
			return "", fmt.Errorf("join: key column %q must exist in both datasets", k)
		}
		isKey[k] = true
		conditions = append(conditions, "l."+quoteIdent(k)+" = r."+quoteIdent(k))
	}
	selected := []string{}
	for _, c := range left.Columns {
		selected = append(selected, "l."+quoteIdent(c.Name))
	}
	for _, c := range joinRightColumns(left.Columns, right.Columns, isKey) {
		selected = append(selected, "r."+quoteIdent(c.input)+" AS "+quoteIdent(c.output))
	}
	return "SELECT " + strings.Join(selected, ", ") + " FROM " +
		"(SELECT *, row_number() OVER () AS " + li + " FROM " + lsrc + ") l " + join.how + " JOIN " +
		"(SELECT *, row_number() OVER () AS " + ri + " FROM " + rsrc + ") r ON " + strings.Join(conditions, " AND ") +
		" ORDER BY l." + li + ", r." + ri + " NULLS FIRST", nil
}

type joinColumn struct{ input, output string }

func joinRightColumns(left, right []domain.Column, isKey map[string]bool) []joinColumn {
	taken := make(map[string]bool, len(left)+len(right))
	for _, c := range left {
		taken[strings.ToLower(c.Name)] = true
	}
	var columns []joinColumn
	for _, c := range right {
		if isKey[c.Name] {
			continue
		}
		name := c.Name
		for n := 1; taken[strings.ToLower(name)]; n++ {
			name = c.Name + "_right"
			if n > 1 {
				name = fmt.Sprintf("%s_right_%d", c.Name, n)
			}
		}
		taken[strings.ToLower(name)] = true
		columns = append(columns, joinColumn{input: c.Name, output: name})
	}
	return columns
}

// JoinKeys returns a join's params.on as a list of column names.
func JoinKeys(spec domain.TransformSpec) []string { return joinKeys(spec) }

// joinKeys returns params.on as a list of column names.
func joinKeys(spec domain.TransformSpec) []string {
	var keys []string
	switch on := spec.Params["on"].(type) {
	case []any:
		for _, k := range on {
			if name, ok := k.(string); ok && name != "" {
				keys = append(keys, name)
			}
		}
	case []string:
		for _, name := range on {
			if name != "" {
				keys = append(keys, name)
			}
		}
	case string:
		if on != "" {
			keys = []string{on}
		}
	}
	return keys
}

// JoinMatchesOne and JoinMatchesMany are the values of a join's params.matches.
const (
	JoinMatchesOne  = "one"
	JoinMatchesMany = "many"
)

// joinSpec is a validated join step.
type joinSpec struct {
	keys    []string
	how     string // INNER or LEFT
	matches string // JoinMatchesOne requires the reference to be unique on keys
}

// parseJoin reads a join's params.on, params.how ("inner", the default, or
// "left") and params.matches ("one", the default, or "many").
func parseJoin(spec domain.TransformSpec) (joinSpec, error) {
	j := joinSpec{keys: joinKeys(spec), how: "INNER", matches: JoinMatchesOne}
	if len(j.keys) == 0 {
		return j, fmt.Errorf("join: params.on needs at least one key column")
	}
	switch spec.Params["how"] {
	case nil, "", "inner":
	case "left":
		j.how = "LEFT"
	default:
		return j, fmt.Errorf("join: params.how must be \"inner\" or \"left\"")
	}
	switch spec.Params["matches"] {
	case nil, "", JoinMatchesOne:
	case JoinMatchesMany:
		j.matches = JoinMatchesMany
	default:
		return j, fmt.Errorf("join: params.matches must be %q or %q", JoinMatchesOne, JoinMatchesMany)
	}
	return j, nil
}

// checkJoinReference rejects a join whose reference repeats a (non-null) key
// unless params.matches is "many": a repeated key would silently add a row
// to the result for every extra match.
func (s *Store) checkJoinReference(ctx context.Context, right *domain.Dataset, spec domain.TransformSpec) error {
	join, err := parseJoin(spec)
	if err != nil || join.matches == JoinMatchesMany {
		return err
	}
	keys := join.keys
	repeated, rows, example, err := s.RepeatedKeys(ctx, right.SnapshotPath, keys)
	if err != nil {
		return fmt.Errorf("join: check reference keys: %w", err)
	}
	if repeated == 0 {
		return nil
	}
	name := right.Name
	if name == "" {
		name = "the reference"
	}
	first := ""
	if example != "" {
		first = " (for example " + example + ")"
	}
	// A data problem, not a recipe error: report it as a failed check so
	// headless runs exit 3 like other rejected data.
	return &CheckError{Summary: fmt.Sprintf("join: %s has %d key value(s) on %s that appear on more than one row (%d rows)%s; "+
		"each would repeat matching input rows. Remove the duplicates first (dedup_rows on the reference), "+
		"or set matches: many to keep every match", name, repeated, strings.Join(keys, ", "), rows, first)}
}

// RepeatedKeys counts the key values (all key columns non-null) that appear
// on more than one row of a snapshot, the rows they cover, and one example
// such as "id=7".
func (s *Store) RepeatedKeys(ctx context.Context, snapshotPath string, keys []string) (repeated, rows int64, example string, err error) {
	if len(keys) == 0 {
		return 0, 0, "", fmt.Errorf("no key columns")
	}
	quoted := make([]string, len(keys))
	notNull := make([]string, len(keys))
	parts := make([]string, len(keys))
	for i, k := range keys {
		quoted[i] = quoteIdent(k)
		notNull[i] = quoteIdent(k) + " IS NOT NULL"
		parts[i] = quoteLiteral(k+"=") + " || CAST(" + quoteIdent(k) + " AS VARCHAR)"
	}
	query := "SELECT count(*), coalesce(sum(n), 0), coalesce(min(example), '') FROM (SELECT count(*) AS n, concat_ws(', ', " +
		strings.Join(parts, ", ") + ") AS example FROM " + SnapshotSource(snapshotPath) + " WHERE " + strings.Join(notNull, " AND ") +
		" GROUP BY " + strings.Join(quoted, ", ") + " HAVING count(*) > 1)"
	err = s.db.QueryRowContext(ctx, query).Scan(&repeated, &rows, &example)
	return repeated, rows, example, err
}
