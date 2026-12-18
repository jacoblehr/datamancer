package reference

import (
	"fmt"
	"testing"

	"datamancer/src/backend/domain"
)

// Mixed columns used to sort by a per-pair numeric-or-text comparator, which is
// not transitive ("9" < "10" numerically, "10" < "9a" < "9" as text). The total
// order is nulls, numbers by value, then text; ties keep their original order.
func TestSortRowsUsesTotalOrder(t *testing.T) {
	values := []any{"9a", "10", nil, "9", "abc", "1.0", "1", "-2", "+Inf"}
	ds := &domain.Dataset{Columns: []domain.Column{{Name: "v"}}}
	for _, v := range values {
		ds.Rows = append(ds.Rows, domain.Row{"v": v})
	}
	for direction, want := range map[string]string{
		"asc":  "[<nil> -2 1.0 1 9 10 +Inf 9a abc]",
		"desc": "[abc 9a +Inf 10 9 1.0 1 -2 <nil>]",
	} {
		out, err := Apply(ds, domain.TransformSpec{Op: domain.OpSortRows, Params: map[string]any{"column": "v", "direction": direction}})
		if err != nil {
			t.Fatal(err)
		}
		var got []any
		for _, row := range out.Rows {
			got = append(got, row["v"])
		}
		if fmt.Sprint(got) != want {
			t.Errorf("%s: got %v, want %s", direction, got, want)
		}
	}
}
