package dsl

import (
	"slices"
	"testing"
)

// The classic expression language is frozen: saved recipes and replays must
// keep their results, and new capability goes into typed SQL expressions
// (lang: sql). This test makes growing or changing the classic language a
// deliberate act: a failure here means a function was added, removed or had
// its arity changed. Update the list below only after deciding that the change
// is a bug fix or a deliberate exception, and say so in the commit.
func TestClassicFunctionsAreFrozen(t *testing.T) {
	frozen := []Function{
		{"coalesce", 1, -1},
		{"contains", 2, 2},
		{"ends_with", 2, 2},
		{"extract_domain", 1, 1},
		{"if", 3, 3},
		{"is_blank", 1, 1},
		{"is_valid_email", 1, 1},
		{"lower", 1, 1},
		{"map", 2, 2},
		{"normalize_whitespace", 1, 1},
		{"parse_date", 1, 1},
		{"parse_number", 1, 1},
		{"regex_extract", 2, 2},
		{"replace", 3, 3},
		{"split", 2, 2},
		{"starts_with", 2, 2},
		{"trim", 1, 1},
		{"upper", 1, 1},
	}
	if got := Functions(); !slices.Equal(got, frozen) {
		t.Errorf("the classic function table changed.\n got:  %v\n want: %v\nThe classic language is frozen (see this file); add new capability to typed SQL expressions instead.", got, frozen)
	}
}

// The classic grammar stays one value or one comparison: arithmetic and
// and/or must keep failing to parse, so they cannot appear by accident.
func TestClassicGrammarIsFrozen(t *testing.T) {
	for _, expr := range []string{"a + b", "a * 2", "a - 1", "a / b", "a && b", "a || b", "a and b", "a or b", "not a", "a == 1 == 2"} {
		if _, err := Parse(expr); err == nil {
			t.Errorf("%q parses in the classic language; its grammar is frozen", expr)
		}
	}
	for _, expr := range []string{"a", "a == 1", `a != "x"`, "a < 2", "a >= 3", "lower(trim(a))", `if(a == 1, "x", "y")`} {
		if _, err := Parse(expr); err != nil {
			t.Errorf("%q no longer parses: %v", expr, err)
		}
	}
}
