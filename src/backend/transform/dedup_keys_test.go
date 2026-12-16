package transform

import (
	"math"
	"testing"

	"datamancer/src/backend/domain"
)

func TestDedupKeysDoNotCollideOnDelimitersOrNullStrings(t *testing.T) {
	ds := &domain.Dataset{Columns: []domain.Column{{Name: "a"}, {Name: "b"}}, RowCount: 4, Rows: []domain.Row{
		{"a": "a|b", "b": "c"}, {"a": "a", "b": "b|c"}, {"a": nil, "b": ""}, {"a": "<nil>", "b": ""},
	}}
	got, err := Apply(ds, domain.TransformSpec{Op: domain.OpDedupRows})
	if err != nil || got.RowCount != 4 {
		t.Fatalf("distinct tuples were lost: %+v, %v", got, err)
	}
	if _, err := Apply(ds, domain.TransformSpec{Op: domain.OpDedupRows, Params: map[string]any{"columns": []any{"missing"}}}); err == nil {
		t.Fatal("missing key column must not dedup every row to one")
	}
	ds.Rows = []domain.Row{{"a": math.NaN()}}
	ds.RowCount = 1
	if _, err := Apply(ds, domain.TransformSpec{Op: domain.OpDedupRows}); err == nil {
		t.Fatal("invalid JSON row keys must not silently share an empty key")
	}
}
