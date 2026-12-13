package duckdb

import (
	"slices"
	"strings"
	"testing"
)

func TestSQLExpressionsThatAreAllowed(t *testing.T) {
	cases := map[string][]string{
		"qty * price":                         {"price", "qty"},
		"qty * price + 1":                     {"price", "qty"},
		"round(price * 1.2, 2)":               {"price"},
		"qty > 3 AND price < 2 OR name = 'a'": {"name", "price", "qty"},
		"NOT (qty > 3)":                       {"qty"},
		"name IS NULL":                        {"name"},
		"name IN ('a', 'b')":                  {"name"},
		"name NOT IN ('a')":                   {"name"},
		"qty BETWEEN 1 AND 5":                 {"qty"},
		"CASE WHEN qty > 3 THEN 'big' WHEN qty > 1 THEN 'mid' ELSE 'small' END": {"qty"},
		"coalesce(name, 'x')":                        {"name"},
		"CAST(qty AS VARCHAR) || '-' || upper(name)": {"name", "qty"},
		"TRY_CAST(name AS DOUBLE)":                   {"name"},
		"lower(trim(name))":                          {"name"},
		"regexp_replace(name, '[^0-9]', '', 'g')":    {"name"},
		"name LIKE 'a%'":                             {"name"},
		"year(d)":                                    {"d"},
		"d + INTERVAL 7 DAY":                         {"d"},
		"date_diff('day', d, d)":                     {"d"},
		"strptime(name, '%d/%m/%Y')":                 {"name"},
		"qty // 2 + qty % 2":                         {"qty"},
		"-qty":                                       {"qty"},
		`"unit price" * qty`:                         {"qty", "unit price"},
		"1 + 2":                                      {},
		"LOWER(name)":                                {"name"}, // function names are case-insensitive
	}
	for expr, want := range cases {
		got, err := CheckSQLExpression(expr)
		if err != nil {
			t.Errorf("%s: %v", expr, err)
			continue
		}
		if !slices.Equal(got, want) && !(len(got) == 0 && len(want) == 0) {
			t.Errorf("%s: columns %v, want %v", expr, got, want)
		}
	}
}

func TestSQLExpressionsThatAreRefused(t *testing.T) {
	cases := []struct{ expr, want string }{
		{"", "empty"},
		{"   ", "empty"},
		{"random()", `"random" is not allowed`},
		{"uuid()", `"uuid" is not allowed`},
		{"now()", `"now" is not allowed`},
		{"current_date", "not allowed"},
		{"getenv('HOME')", `"getenv" is not allowed`},
		{"read_csv('/etc/passwd')", "not allowed"},
		{"(SELECT count(*) FROM t)", "subqueries"},
		{"qty = ANY([1, 2])", "not allowed"},
		{"sum(qty)", `"sum" is not allowed`},
		{"count(*)", "not allowed"},
		{"row_number() OVER ()", "window functions"},
		{"[1, 2]", `"list_value" is not allowed`},
		{"{'a': 1}", `"struct_pack" is not allowed`},
		{"name[1]", "not allowed"},
		{"$1", "parameters"},
		{"*", "not allowed"},
		{"t.qty", "without a table prefix"},
		{"main.t.qty", "without a table prefix"},
		{"qty::BLOB", "casting to blob"},
		{"repeat('x', 1000000000)", `"repeat" is not allowed`},
		{"lpad('x', 1000000000, 'y')", `"lpad" is not allowed`},
		{"generate_series(1, 10)", "not allowed"},
		{"qty +", "invalid expression"},
		{"qty ==", "the expression is incomplete: nothing follows =="},
		{"qty >", "invalid expression"},
		{"CASE WHEN qty", "invalid expression"},
	}
	for _, c := range cases {
		_, err := CheckSQLExpression(c.expr)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: error %v, want one containing %q", c.expr, err, c.want)
		}
	}
}

// Whatever is smuggled around the expression must be refused, not run.
func TestSQLExpressionsCannotEscapeTheirPosition(t *testing.T) {
	for _, expr := range []string{
		"1) AS y, (2",
		"1 FROM t WHERE qty > 0 --",
		"1 FROM other",
		"1 FROM t; DROP TABLE t; --",
		"1) FROM t UNION SELECT name FROM t --",
		"1 FROM t ORDER BY 1 --",
		"1 FROM t LIMIT 1 --",
		"1 FROM t GROUP BY 1 --",
		"1 FROM t HAVING true --",
		"DISTINCT qty",
		"qty AS other",
		"1; SELECT 2",
		"1) AS x FROM t, (SELECT 1",
		"WITH a AS (SELECT 1) SELECT 1",
	} {
		if cols, err := CheckSQLExpression(expr); err == nil {
			t.Errorf("%q was accepted (columns %v)", expr, cols)
		}
	}
}

func TestSQLExpressionsAreBounded(t *testing.T) {
	if _, err := CheckSQLExpression(strings.Repeat("1 + ", 3000) + "1"); err == nil || !strings.Contains(err.Error(), "longer than") {
		t.Errorf("a very long expression: %v", err)
	}
	many := "coalesce(" + strings.Repeat("qty, ", 600) + "qty)" // shallow and wide: over the node limit, not the depth limit
	if _, err := CheckSQLExpression(many); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Errorf("a very large expression: %v", err)
	}
	deep := strings.Repeat("abs(", 120) + "qty" + strings.Repeat(")", 120)
	if _, err := CheckSQLExpression(strings.Repeat("qty + ", 60) + "qty"); err != nil {
		t.Errorf("a 61-term sum is legitimate: %v", err)
	}
	if _, err := CheckSQLExpression(deep); err == nil || !strings.Contains(err.Error(), "levels deep") {
		t.Errorf("a deeply nested expression: %v", err)
	}
	if _, err := CheckSQLExpression("name = 'a\x00b'"); err == nil {
		t.Error("a null character was accepted")
	}
}

func TestEveryAllowedFunctionIsDeterministic(t *testing.T) {
	for _, banned := range []string{"random", "uuid", "now", "today", "current_date", "current_timestamp", "get_current_timestamp",
		"getenv", "sleep", "nextval", "read_csv", "glob", "repeat", "lpad", "rpad", "generate_series", "range", "error", "version"} {
		if _, ok := sqlExpressionFunctions[banned]; ok {
			t.Errorf("%s must not be allowed: a replayed run must reproduce the original", banned)
		}
	}
	if groups := SQLExpressionFunctions(); len(groups["operator"]) == 0 || !slices.IsSorted(groups["text"]) {
		t.Errorf("function groups: %v", groups)
	}
}

func FuzzCheckSQLExpression(f *testing.F) {
	for _, seed := range []string{"qty * price", "1 FROM t", "(SELECT 1)", "a\x00b", "'", `"`, "CASE WHEN", "((((", "1) AS y, (2"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, expr string) {
		// Any input must return, never panic; an accepted one must read only plain column names.
		cols, err := CheckSQLExpression(expr)
		if err == nil {
			for _, c := range cols {
				if c == "" {
					t.Fatalf("%q accepted with an empty column name", expr)
				}
			}
		}
	})
}
