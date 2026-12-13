package duckdb

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"refinery/src/backend/domain"
)

// Every cookbook entry must be accepted by the allow-list and produce its
// stated result through the real engine, as a derived column or a filter.
func TestCookbookEntriesRunAndGiveTheirStatedResult(t *testing.T) {
	entries := SQLExpressionCookbook()
	if len(entries) < 15 {
		t.Fatalf("the cookbook is thin: %d entries", len(entries))
	}
	s := openTestStore(t)
	seen := map[string]bool{}
	for i, e := range entries {
		if e.Task == "" || e.Expression == "" || e.Want == "" || len(e.Input) == 0 {
			t.Errorf("entry %d is incomplete: %+v", i, e)
			continue
		}
		if seen[e.Task] {
			t.Errorf("duplicate task %q", e.Task)
		}
		seen[e.Task] = true
		if _, err := CheckSQLExpression(e.Expression); err != nil {
			t.Errorf("%s: the allow-list refuses its own cookbook: %v", e.Task, err)
			continue
		}
		names := make([]string, 0, len(e.Input))
		for name := range e.Input {
			names = append(names, name)
		}
		sort.Strings(names)
		var parts []string
		for _, name := range names {
			parts = append(parts, e.Input[name]+" AS "+quoteIdent(name))
		}
		table := fmt.Sprintf("cookbook_%d", i)
		ds := snapshotOf(t, s, table, "SELECT "+strings.Join(parts, ", "))

		if e.Filter {
			spec := domain.TransformSpec{Op: domain.OpFilterRows, Params: map[string]any{"lang": "sql", "expression": e.Expression}}
			query, err := s.TransformQuery(t.Context(), ds.SnapshotPath, ds.Columns, spec, ds.RowCount)
			if err != nil {
				t.Errorf("%s: %v", e.Task, err)
				continue
			}
			var kept int
			if err := s.DB().QueryRowContext(t.Context(), "SELECT count(*) FROM ("+query+")").Scan(&kept); err != nil {
				t.Errorf("%s: %v", e.Task, err)
				continue
			}
			got := map[int]string{1: "kept", 0: "dropped"}[kept]
			if got != e.Want {
				t.Errorf("%s: %s, want %s", e.Task, got, e.Want)
			}
			continue
		}
		spec := domain.TransformSpec{Op: domain.OpDerived, OutputColumn: "result", Params: map[string]any{"lang": "sql", "expression": e.Expression}}
		query, err := s.TransformQuery(t.Context(), ds.SnapshotPath, ds.Columns, spec, ds.RowCount)
		if err != nil {
			t.Errorf("%s: %v", e.Task, err)
			continue
		}
		var got *string
		if err := s.DB().QueryRowContext(t.Context(), "SELECT CAST(result AS VARCHAR) FROM ("+query+")").Scan(&got); err != nil {
			t.Errorf("%s: %v", e.Task, err)
			continue
		}
		text := "<null>"
		if got != nil {
			text = *got
		}
		if text != e.Want {
			t.Errorf("%s: %q, want %q", e.Task, text, e.Want)
		}
	}
}
