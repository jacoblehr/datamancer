package duckdb

import (
	"strconv"
	"testing"

	"datamancer/src/backend/domain"
)

// The guided setup saves these strict casts. An unreadable value must fail the
// run, never turn into an empty value that compares as equal.
func TestCompareStrictParseExpressionsFailOnUnreadableValues(t *testing.T) {
	s := openTestStore(t)
	cases := []struct{ expression, good, bad string }{
		{`CAST(NULLIF(TRIM("v"), '') AS DOUBLE)`, "10", "bad"},
		{`CAST(NULLIF(TRIM("v"), '') AS DOUBLE)`, "10", "1,50"},
		{`CAST(strptime(NULLIF(TRIM("v"), ''), '%d/%m/%Y') AS DATE)`, "31/12/2025", "bad"},
	}
	for i, c := range cases {
		name := "parse" + strconv.Itoa(i)
		expected := compareSnapshotOf(t, s, name+"e", "SELECT 1 AS id, "+quoteLiteral(c.bad)+" AS v")
		actual := compareSnapshotOf(t, s, name+"a", "SELECT 1 AS id, "+quoteLiteral(c.bad)+" AS v")
		for _, ds := range []*domain.Dataset{expected, actual} {
			ds.ID = name
			ds.Columns = []domain.Column{{Name: "id", Type: domain.ColumnTypeInteger}, {Name: "v", Type: domain.ColumnTypeString}}
		}
		_, err := s.compareSummaryOf(t, expected, actual, domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{
			"keys":   []any{map[string]any{"expected": "id", "actual": "id"}},
			"fields": []any{map[string]any{"expected": "v", "actual": "v", "expected_expression": c.expression, "actual_expression": c.expression}},
		}})
		if err == nil {
			t.Fatalf("%q compared as a match after %s", c.bad, c.expression)
		}
	}
}
