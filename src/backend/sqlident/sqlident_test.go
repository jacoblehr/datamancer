package sqlident

import "testing"

func TestQuoting(t *testing.T) {
	for _, tc := range []struct{ name, want string }{
		{"a", `"a"`},
		{`we"ird`, `"we""ird"`},
		{"", `""`},
	} {
		if got := Quote(tc.name); got != tc.want {
			t.Errorf("Quote(%q) = %s, want %s", tc.name, got, tc.want)
		}
	}
	for _, tc := range []struct{ name, want string }{
		{"schema.table", `"schema"."table"`},
		{" schema . table ", `"schema"."table"`},
		{"a..b", `"a"."b"`},
		{`x"y.z`, `"x""y"."z"`},
		{"", ""},
	} {
		if got := QuoteQualified(tc.name); got != tc.want {
			t.Errorf("QuoteQualified(%q) = %s, want %s", tc.name, got, tc.want)
		}
	}
}
