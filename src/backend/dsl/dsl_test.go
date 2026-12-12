package dsl

import (
	"slices"
	"strings"
	"testing"
)

// Evaluation semantics are checked against DuckDB in duckdb/dsl_test.go;
// these tests cover parsing and validation, which the UI relies on to reject
// a malformed expression before it reaches a run.

func TestParseRejectsMalformedExpressions(t *testing.T) {
	for _, expr := range []string{
		"",
		"lower(",
		"lower(name",
		"lower(name,)",
		`"unterminated`,
		"name ==",
		"name extra",
		"(name)",
		"1.2.3",
		"-",
		"lower(.)",
		"name @ 1",
	} {
		if _, err := Parse(expr); err == nil {
			t.Errorf("Parse(%q) succeeded, want an error", expr)
		}
	}
}

func TestParseBuildsExpressionTrees(t *testing.T) {
	e, err := Parse(`if(status == "ACTIVE", lower(trim(name)), "inactive")`)
	if err != nil {
		t.Fatal(err)
	}
	if e.Kind != ExprConditional || len(e.Args) != 3 {
		t.Fatalf("root: %+v", e)
	}
	cond := e.Args[0]
	if cond.Kind != ExprBinary || cond.Op != "==" || cond.Left.Kind != ExprColumn || cond.Left.Value != "status" || cond.Right.Value != "ACTIVE" {
		t.Fatalf("condition: %+v", cond)
	}
	if inner := e.Args[1]; inner.Name != "lower" || inner.Args[0].Name != "trim" || inner.Args[0].Args[0].Value != "name" {
		t.Fatalf("nested call: %+v", inner)
	}
}

func TestValidateExpr(t *testing.T) {
	cases := []struct {
		expr string
		want string // substring of the first problem; "" = valid
	}{
		{`lower(trim(email))`, ""},
		{`coalesce(a)`, ""},
		{`coalesce(a, b, c, "x")`, ""},
		{`coalesce()`, "coalesce: expected 1 or more args, got 0"},
		{`split(name, " ")`, ""},
		{`split(name, " ", 1)`, "split"},
		{`regex_extract(a, "x", 1)`, "regex_extract"},
		{`parse_date(a, "%Y")`, "parse_date"},
		{`if(1, 2)`, "if"},
		{`frobnicate(name)`, "frobnicate"},
		{`lower()`, "lower"},
		{`lower(a, b)`, "lower"},
		{`replace(a, "x")`, "replace"},
		{`upper(frobnicate(name))`, "frobnicate"},
	}
	for _, tc := range cases {
		e, err := Parse(tc.expr)
		if err != nil {
			t.Fatalf("Parse(%q): %v", tc.expr, err)
		}
		problems := ValidateExpr(e)
		if tc.want == "" {
			if len(problems) != 0 {
				t.Errorf("ValidateExpr(%q) = %v, want none", tc.expr, problems)
			}
			continue
		}
		if len(problems) == 0 || !strings.Contains(problems[0], tc.want) {
			t.Errorf("ValidateExpr(%q) = %v, want a problem mentioning %q", tc.expr, problems, tc.want)
		}
	}
}

func TestValidateExprChecksBothComparisonOperands(t *testing.T) {
	e, err := Parse(`lower() == missing(name)`)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"lower: expected 1-1 args, got 0", "unknown function: missing"}
	if got := ValidateExpr(e); !slices.Equal(got, want) {
		t.Fatalf("ValidateExpr() = %v, want %v", got, want)
	}
}

func TestFunctionsExposeSortedAuthoringSignatures(t *testing.T) {
	want := []Function{
		{"coalesce", 1, -1}, {"contains", 2, 2}, {"ends_with", 2, 2},
		{"extract_domain", 1, 1}, {"if", 3, 3}, {"is_blank", 1, 1},
		{"is_valid_email", 1, 1}, {"lower", 1, 1}, {"map", 2, 2},
		{"normalize_whitespace", 1, 1}, {"parse_date", 1, 1}, {"parse_number", 1, 1},
		{"regex_extract", 2, 2}, {"replace", 3, 3}, {"split", 2, 2},
		{"starts_with", 2, 2}, {"trim", 1, 1}, {"upper", 1, 1},
	}
	if got := Functions(); !slices.Equal(got, want) {
		t.Fatalf("Functions() = %v, want %v", got, want)
	}
}

// User-authored expressions reach the parser, validator and evaluator
// directly; none of them may panic on any input.
func FuzzParseValidateEval(f *testing.F) {
	for _, seed := range []string{
		`lower(trim(email))`, `extract_domain(email)`, `if(status == "ACTIVE", "active", "inactive")`,
		`coalesce(name, "Unknown")`, `amount * 2 + 1`, `a >= 3 && b != "x"`, `map(code, "A")`,
		`regex_extract(s, "(a+")`, `parse_date(d, "%Y")`, `split(s, ",", 9)`, `1 / 0`, `"\"`,
	} {
		f.Add(seed)
	}
	row := map[string]interface{}{"email": "a@b.io", "status": "ACTIVE", "name": nil, "amount": "12.5", "a": 4, "b": "y", "code": "A", "s": "aa,b", "d": "2024"}
	f.Fuzz(func(t *testing.T, expr string) {
		e, err := Parse(expr)
		if err != nil {
			return
		}
		if len(ValidateExpr(e)) > 0 {
			return
		}
		_, _ = EvalRow(e, row)
	})
}
