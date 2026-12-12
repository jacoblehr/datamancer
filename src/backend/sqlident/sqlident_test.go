package sqlident

import (
	"testing"

	"refinery/src/backend/domain"
)

func TestQuoting(t *testing.T) {
	if QuoteChar(domain.DatasetSourceMySQL) != "`" || QuoteChar(domain.DatasetSourcePostgres) != `"` || QuoteChar(domain.DatasetSourceSQLite) != `"` {
		t.Fatal("wrong quote character")
	}
	for _, tc := range []struct{ name, quote, want string }{
		{"a", `"`, `"a"`},
		{`we"ird`, `"`, `"we""ird"`},
		{"back`tick", "`", "`back``tick`"},
		{"", `"`, `""`},
	} {
		if got := Quote(tc.name, tc.quote); got != tc.want {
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
		if got := QuoteQualified(tc.name, `"`); got != tc.want {
			t.Errorf("QuoteQualified(%q) = %s, want %s", tc.name, got, tc.want)
		}
	}
}
