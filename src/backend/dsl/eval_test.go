package dsl

import (
	"fmt"
	"reflect"
	"testing"
)

func TestEvalCallFunctions(t *testing.T) {
	m := map[string]interface{}{"a": "A"}
	for _, tc := range []struct {
		name string
		args []interface{}
		want interface{}
	}{
		{"trim", []interface{}{" \t x \n"}, "x"},
		{"trim", nil, ""},
		{"trim", []interface{}{nil}, ""},
		{"lower", []interface{}{"AbC"}, "abc"},
		{"upper", []interface{}{"AbC"}, "ABC"},
		{"normalize_whitespace", []interface{}{"  a \t b\n\nc "}, "a b c"},
		{"replace", []interface{}{"aXbX", "X", "-"}, "a-b-"},
		{"replace", []interface{}{"aXb", "X"}, "aXb"},
		{"extract_domain", []interface{}{"a@b.com"}, "b.com"},
		{"extract_domain", []interface{}{"@b.com"}, "b.com"},
		{"extract_domain", []interface{}{"nope"}, nil},
		{"coalesce", []interface{}{nil, "", "x", "y"}, "x"},
		{"coalesce", []interface{}{nil, ""}, nil},
		{"coalesce", []interface{}{}, nil},
		{"is_blank", []interface{}{" \t"}, true},
		{"is_blank", []interface{}{nil}, true},
		{"is_blank", []interface{}{" a "}, false},
		{"is_valid_email", []interface{}{"a.b+c@d-e.co"}, true},
		{"is_valid_email", []interface{}{"a@b"}, false},
		{"is_valid_email", []interface{}{"a@b.c"}, false},
		{"is_valid_email", []interface{}{"x a@b.com"}, false},
		{"contains", []interface{}{"hello", "ell"}, true},
		{"contains", []interface{}{"hello", "z"}, false},
		{"contains", []interface{}{"hello"}, false},
		{"starts_with", []interface{}{"hello", "he"}, true},
		{"starts_with", []interface{}{"hello", "lo"}, false},
		{"starts_with", []interface{}{"hello"}, false},
		{"ends_with", []interface{}{"hello", "lo"}, true},
		{"ends_with", []interface{}{"hello", "he"}, false},
		{"ends_with", []interface{}{"hello"}, false},
		{"split", []interface{}{"a,b,c", ","}, []string{"a", "b", "c"}},
		{"split", []interface{}{"a,b"}, []string{"a,b"}},
		{"regex_extract", []interface{}{"abc", `\d+`}, nil},
		{"regex_extract", []interface{}{"abc"}, "abc"},
		// The group argument is accepted but ignored: the leftmost match wins.
		{"regex_extract", []interface{}{"id-42", `id-(\d+)`, 1}, "id-42"},
		{"split", []interface{}{"a,b", ",", 1}, []string{"a", "b"}},
		{"parse_date", []interface{}{"2025-03-04", "%Y"}, "2025-03-04"},
		{"parse_date", []interface{}{"2025-03-04"}, "2025-03-04"},
		{"parse_date", []interface{}{" 03/04/2025 "}, "2025-03-04"},
		{"parse_date", []interface{}{"04-03-2025"}, "2025-03-04"},
		{"parse_date", []interface{}{"March 4, 2025"}, "2025-03-04"},
		{"parse_date", []interface{}{"soon"}, nil},
		{"parse_number", []interface{}{" 1,234.5 "}, 1234.5},
		{"parse_number", []interface{}{"abc"}, nil},
		{"if", []interface{}{true, "y", "n"}, "y"},
		{"if", []interface{}{"no", "y", "n"}, "n"},
		{"map", []interface{}{"a", m}, "A"},
		{"map", []interface{}{"z", m}, "z"},
		{"map", []interface{}{"a"}, "a"},
		{"map", []interface{}{"a", "notamap"}, "a"},
	} {
		got, err := evalCall(tc.name, tc.args)
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s(%v) = %#v, %v; want %#v", tc.name, tc.args, got, err, tc.want)
		}
	}
}

func TestEvalCallErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []interface{}
	}{
		{"if", []interface{}{true, "y"}},
		{"regex_extract", []interface{}{"a", "("}},
		{"nope", nil},
	} {
		if got, err := evalCall(tc.name, tc.args); err == nil {
			t.Errorf("%s(%v) = %v, want an error", tc.name, tc.args, got)
		}
	}
}

func TestEvalBinaryOperators(t *testing.T) {
	for _, tc := range []struct {
		op          string
		left, right interface{}
		want        interface{}
	}{
		{"==", "1", 1, true}, {"==", "a", "b", false}, {"!=", "a", "b", true}, {"!=", 1, "1", false},
		{"<", "2", "10", true}, {"<", "10", "2", false}, {"<", 2, 2, false},
		{"<=", 2, 2, true}, {"<=", 3, 2, false},
		{">", "10", "2", true}, {">", 2, 2, false},
		{">=", 2, 2, true}, {">=", 1, 2, false},
		{"+", "1", "2", 3.0}, {"+", "a", "b", "ab"}, {"+", "1", "b", "1b"}, {"+", "a", "1", "a1"},
		{"-", 5, 3, 2.0}, {"*", 4, 2.5, 10.0}, {"/", 9, 2, 4.5}, {"/", 1, 0, nil},
		{"&&", true, false, false}, {"&&", "yes", 1.0, true}, {"and", false, true, false},
		{"||", false, "x", true}, {"||", "no", 0.0, false}, {"or", nil, nil, false},
	} {
		got, err := evalBinary(tc.op, tc.left, tc.right)
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%v %s %v = %#v, %v; want %#v", tc.left, tc.op, tc.right, got, err, tc.want)
		}
	}
	if _, err := evalBinary("%", 1, 2); err == nil {
		t.Error("unknown operator accepted")
	}
}

func TestIsTruthy(t *testing.T) {
	for v, want := range map[string]bool{"": false, "false": false, "FALSE": false, "0": false, "no": false, "No": false, "yes": true, "00": true, "x": true} {
		if got := isTruthy(v); got != want {
			t.Errorf("isTruthy(%q) = %v", v, got)
		}
	}
	for _, tc := range []struct {
		v    interface{}
		want bool
	}{
		{nil, false}, {true, true}, {false, false}, {0.0, false}, {2.5, true}, {0, false}, {3, true},
		{int64(0), false}, {int64(-1), true}, {[]string{}, true}, {struct{}{}, true},
	} {
		if got := isTruthy(tc.v); got != tc.want {
			t.Errorf("isTruthy(%#v) = %v", tc.v, got)
		}
	}
}

func TestParseLexicalForms(t *testing.T) {
	row := map[string]interface{}{"a0": "digit", "a_b": "under", "Z9_": "mixed"}
	for expr, want := range map[string]interface{}{
		`a0`:                      "digit",
		`a_b`:                     "under",
		`Z9_`:                     "mixed",
		`"x\ty\nz\"q\\"`:          "x\ty\nz\"q\\",
		`'it\'s'`:                 "it's",
		`-5`:                      "-5",
		`0`:                       "0",
		`9`:                       "9",
		`replace(a0, "i", "I")`:   "dIgIt",
		`lower( "AB" )`:           "ab",
		`coalesce("", a_b, "z")`:  "under",
		`trim()`:                  "",
		`if(1 == 1, "y", "n")`:    "y",
		`if( 2 > 10 , "y", "n")`:  "n",
		`if(10 >= 10, "y", "n")`:  "y",
		`if(-3 < 2, "y", "n")`:    "y",
		`if(a0 != "digit", 1, 2)`: "2",
	} {
		parsed, err := Parse(expr)
		if err != nil {
			t.Errorf("Parse(%q): %v", expr, err)
			continue
		}
		got, err := EvalRow(parsed, row)
		if err != nil || fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("EvalRow(%q) = %v, %v; want %v", expr, got, err, want)
		}
	}
	for _, bad := range []string{``, `-`, `"open`, `'open`, `lower(`, `lower("a"`, `1 +`, `#`, `a b`, `lower("a",)`} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) accepted", bad)
		}
	}
}

func TestValidateRejectsIgnoredArguments(t *testing.T) {
	for _, expr := range []string{`if(1, 2)`, `trim()`, `parse_date(a, "%Y")`, `split(a, ",", 1)`, `regex_extract(a, "x", 1)`} {
		parsed, err := Parse(expr)
		if err != nil {
			t.Fatalf("Parse(%q): %v", expr, err)
		}
		if len(ValidateExpr(parsed)) == 0 {
			t.Errorf("ValidateExpr(%q) accepted", expr)
		}
	}
}
