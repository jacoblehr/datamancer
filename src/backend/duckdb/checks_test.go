package duckdb

import (
	"strings"
	"testing"

	"datamancer/src/backend/domain"
)

func TestCheckSteps(t *testing.T) {
	s := openTestStore(t)
	data := snapshotOf(t, s, "checks", `SELECT * FROM (VALUES (1, 'a@x'), (2, NULL), (2, 'c@x'), (3, 'd@x')) v(id, email)`)
	check := func(params map[string]any) error {
		t.Helper()
		got, err := runShape(t, s, data, domain.TransformSpec{Op: domain.OpAssert, Params: params})
		if err == nil && len(got.Rows) != 4 {
			t.Fatalf("a passing check changed the data: %d rows", len(got.Rows))
		}
		return err
	}
	cases := []struct {
		params map[string]any
		fail   string // "" = passes
	}{
		{map[string]any{"check": "unique", "columns": []any{"id"}}, "check failed: 1 duplicate value(s) of id"},
		{map[string]any{"check": "unique", "columns": []any{"id", "email"}}, ""},
		{map[string]any{"check": "not_null", "column": "email"}, "check failed: email is 75.0% filled in, below the required 100%"},
		{map[string]any{"check": "not_null", "column": "email", "minPercent": "75"}, ""},
		{map[string]any{"check": "nonblank", "column": "email"}, "check failed: 1 blank value(s) of email"},
		{map[string]any{"check": "nonblank", "column": "id"}, ""},
		{map[string]any{"check": "row_count", "min": 5.0}, "check failed: 4 rows, expected at least 5"},
		{map[string]any{"check": "row_count", "min": "2", "max": "4"}, ""},
	}
	for _, c := range cases {
		err := check(c.params)
		switch {
		case c.fail == "" && err != nil:
			t.Errorf("%v: unexpected failure %v", c.params, err)
		case c.fail != "" && (err == nil || !strings.Contains(err.Error(), c.fail)):
			t.Errorf("%v: got %v, want %q", c.params, err, c.fail)
		}
	}
	for _, bad := range []map[string]any{
		{"check": "unique"},
		{"check": "not_null", "column": "nope"},
		{"check": "not_null", "column": "email", "minPercent": "150"},
		{"check": "row_count"},
		{"check": "sometimes"},
	} {
		if err := check(bad); err == nil || strings.Contains(err.Error(), checkFailedPrefix) {
			t.Errorf("%v: want a configuration error, got %v", bad, err)
		}
	}
}
