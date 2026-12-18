package duckdb

import (
	"strings"
	"testing"

	"datamancer/src/backend/domain"
)

func TestReplacementRelation(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	main := snapshotOf(t, s, "main_data", `SELECT * FROM (VALUES
		('b', NULL, 90), ('A', 'keep', 91), ('a', 'old', 92), (' a', 'spaced', 93),
		('dup', 'one', 94), ('dup', 'two', 95), (NULL, 'no key', 96)) v(id, label, n)`)
	spec := domain.TransformSpec{Op: domain.OpReplaceFromInput, Column: "label", Params: map[string]any{"input": "fix", "key": "id", "value": "replacement"}}
	ref := snapshotOf(t, s, "valid", `SELECT * FROM (VALUES ('a', 'new'), (' a', 'spaced'), ('b', 'filled')) v(id, replacement)`)
	query, changed, err := s.ReplacementRelation(ctx, main, ref, spec)
	if err != nil || changed != 2 {
		t.Fatalf("changes %d: %v", changed, err)
	}
	if err := s.CreateViewAs(ctx, "corrected", query); err != nil {
		t.Fatal(err)
	}
	result, err := s.LoadRows(ctx, "corrected", 0)
	if err != nil {
		t.Fatal(err)
	}
	const want = `[{"id":"b","label":"filled","n":90},{"id":"A","label":"keep","n":91},{"id":"a","label":"new","n":92},{"id":" a","label":"spaced","n":93},{"id":"dup","label":"one","n":94},{"id":"dup","label":"two","n":95},{"id":null,"label":"no key","n":96}]`
	if got := jsonText(result.Rows); got != want {
		t.Fatalf("ordered rows %s, want %s", got, want)
	}
	if cols, err := s.DescribeTable(ctx, "corrected"); err != nil || jsonText(cols) != jsonText(main.Columns) {
		t.Fatalf("output schema %v, want %v: %v", cols, main.Columns, err)
	}
	for _, tc := range []struct{ name, sql, reason string }{
		{"secrets", `VALUES ('secret-key', 'sensitive-value')`, "1 keys with no match"},
		{"duplicate", `VALUES ('a', 'same'), ('a', 'same')`, "1 duplicate keys"},
		{"blank", `VALUES (' ' || chr(9), 'valid'), ('', 'valid'), (NULL::VARCHAR, 'valid')`, "3 blank or null key rows"},
		{"multiple", `VALUES ('dup', 'replacement')`, "1 keys with multiple matches"},
		{"nullable", `VALUES ('a', NULL::VARCHAR)`, "1 null replacement rows"},
		{"type_key", `VALUES (1, 'x')`, "replacement key column"},
		{"type_replacement", `VALUES ('a', 1)`, "replacement column"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := snapshotOf(t, s, tc.name, "SELECT * FROM ("+tc.sql+") v(id, replacement)")
			query, changed, err := s.ReplacementRelation(ctx, main, input, spec)
			if err == nil || !strings.Contains(err.Error(), tc.reason) || strings.Contains(err.Error(), "secret-key") || strings.Contains(err.Error(), "sensitive-value") || query != "" || changed != 0 {
				t.Fatalf("query=%q, changed=%d, err=%v (want %q)", query, changed, err, tc.reason)
			}
		})
	}
	if query, _, err := s.ReplacementRelation(ctx, main, nil, spec); err == nil || query != "" {
		t.Fatalf("unbound replacement reference: %q, %v", query, err)
	}
}
