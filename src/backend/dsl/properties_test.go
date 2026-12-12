package dsl

import (
	"fmt"
	"math/rand/v2"
	"testing"
)

// Exercise the supported comparison and if() grammar with an independent
// integer oracle. Infix arithmetic and grouping are not part of this parser.
func FuzzComparisonOracle(f *testing.F) {
	rng := rand.New(rand.NewPCG(131, 2))
	for op := range 6 {
		for range 12 {
			a, b := int16(rng.Uint32()), int16(rng.Uint32())
			f.Add(a, b, uint8(op))
			f.Add(a, a, uint8(op)) // comparisons must handle equality boundaries
		}
	}
	f.Fuzz(func(t *testing.T, a, b int16, code uint8) {
		type comparison struct {
			op   string
			pass bool
		}
		cases := [...]comparison{{"==", a == b}, {"!=", a != b}, {"<", a < b}, {"<=", a <= b}, {">", a > b}, {">=", a >= b}}
		cmp := cases[int(code)%len(cases)]
		expr := fmt.Sprintf(`if(%d %s %d, "yes", "no")`, a, cmp.op, b)
		want := "no"
		if cmp.pass {
			want = "yes"
		}
		parsed, err := Parse(expr)
		if err != nil {
			t.Fatalf("Parse(%q): %v", expr, err)
		}
		if problems := ValidateExpr(parsed); len(problems) != 0 {
			t.Fatalf("ValidateExpr(%q): %v", expr, problems)
		}
		if got, err := EvalRow(parsed, nil); err != nil || got != want {
			t.Fatalf("EvalRow(%q) = %v, %v; want %q", expr, got, err, want)
		}
	})
}
