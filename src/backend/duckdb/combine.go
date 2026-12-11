package duckdb

import (
	"fmt"
	"strings"

	"refinery/src/backend/domain"
)

// combineSQL builds join and union queries between two snapshots.
//
// join: every input column, then the reference's non-key columns (renamed
// with a "_right" suffix when a name is already taken). Keys match with SQL
// equality, so null keys never match. Input row order is kept; an input row
// matching several reference rows appears once per match, in reference order.
// "left" keeps unmatched input rows with nulls.
//
// union: input rows, then reference rows, with columns matched by name
// (UNION ALL BY NAME); a column missing on one side is null there.
func combineSQL(left, right *domain.Dataset, spec domain.TransformSpec) (string, error) {
	all := append(append([]domain.Column{}, left.Columns...), right.Columns...)
	li, ri := quoteIdent(internalName(all, "__refinery_left")), quoteIdent(internalName(all, "__refinery_right"))
	lsrc, rsrc := SnapshotSource(left.SnapshotPath), SnapshotSource(right.SnapshotPath)
	if spec.Op == domain.OpUnion {
		side := quoteIdent(internalName(all, "__refinery_side"))
		return "SELECT * EXCLUDE (" + side + ", " + li + ") FROM (" +
			"SELECT *, 0 AS " + side + ", row_number() OVER () AS " + li + " FROM " + lsrc +
			" UNION ALL BY NAME " +
			"SELECT *, 1 AS " + side + ", row_number() OVER () AS " + li + " FROM " + rsrc +
			") ORDER BY " + side + ", " + li, nil
	}

	var keys []string
	switch on := spec.Params["on"].(type) {
	case []any:
		for _, k := range on {
			if name, ok := k.(string); ok && name != "" {
				keys = append(keys, name)
			}
		}
	case []string:
		keys = append(keys, on...)
	case string:
		if on != "" {
			keys = []string{on}
		}
	}
	if len(keys) == 0 {
		return "", fmt.Errorf("join: params.on needs at least one key column")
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
	for _, k := range keys {
		if !has(left.Columns, k) || !has(right.Columns, k) {
			return "", fmt.Errorf("join: key column %q must exist in both datasets", k)
		}
		isKey[k] = true
		conditions = append(conditions, "l."+quoteIdent(k)+" = r."+quoteIdent(k))
	}
	how := "INNER"
	switch spec.Params["how"] {
	case nil, "", "inner":
	case "left":
		how = "LEFT"
	default:
		return "", fmt.Errorf("join: params.how must be \"inner\" or \"left\"")
	}
	selected := []string{}
	taken := map[string]bool{}
	for _, c := range left.Columns {
		selected = append(selected, "l."+quoteIdent(c.Name))
		taken[strings.ToLower(c.Name)] = true
	}
	for _, c := range right.Columns {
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
		selected = append(selected, "r."+quoteIdent(c.Name)+" AS "+quoteIdent(name))
	}
	return "SELECT " + strings.Join(selected, ", ") + " FROM " +
		"(SELECT *, row_number() OVER () AS " + li + " FROM " + lsrc + ") l " + how + " JOIN " +
		"(SELECT *, row_number() OVER () AS " + ri + " FROM " + rsrc + ") r ON " + strings.Join(conditions, " AND ") +
		" ORDER BY l." + li + ", r." + ri + " NULLS FIRST", nil
}
