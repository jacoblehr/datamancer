package server

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// TestExpressionFallbackCost measures what the old expression language pays
// when an expression cannot be compiled to SQL and runs per row in Go. It is
// opt-in, like the large-data benchmark:
//
//	REFINERY_BENCH_ROWS=1000000 go test ./src/backend/server -run ExpressionFallbackCost -v -timeout 1h
//
// Each case runs one derived step over the same generated CSV. "compiled"
// expressions become SQL; "fallback" ones (split, parse_number, mixed-type if)
// go through the Go UDF. The numbers are Phase 23's baseline for typed
// expressions, which must be no slower than the compiled case.
func TestExpressionFallbackCost(t *testing.T) {
	rows, _ := strconv.Atoi(os.Getenv("REFINERY_BENCH_ROWS"))
	if rows <= 0 {
		t.Skip("set REFINERY_BENCH_ROWS to measure expression cost")
	}
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "refinery.db"))
	input := filepath.Join(dir, "input.csv")
	generate := fmt.Sprintf(`COPY (SELECT i AS id,
	    'User' || (i %% 5000011) || '@Example.COM' AS email,
	    ['North', 'South', 'East', 'West'][1 + (i %% 4)] AS region,
	    '$' || round(((i * 7919) %% 100000) / 100.0, 2) AS price
	  FROM range(%d) t(i)) TO %s (HEADER, DELIMITER ',')`, rows, sqlLiteral(input))
	if err := s.duckDB.ExecSQL(t.Context(), generate); err != nil {
		t.Fatal(err)
	}

	cases := []struct{ name, step string }{
		{"baseline: trim column (SQL)", `{id: s, type: transform, column: email, op: trim}`},
		{"compiled: lower(trim(email))", `{id: s, type: transform, op: derived, outputColumn: out, params: {expression: 'lower(trim(email))'}}`},
		{"compiled: if(region == \"North\", ...)", `{id: s, type: transform, op: derived, outputColumn: out, params: {expression: 'if(region == "North", "n", "other")'}}`},
		{"fallback: split(email, \"@\")", `{id: s, type: transform, op: derived, outputColumn: out, params: {expression: 'split(email, "@")'}}`},
		{"fallback: parse_number(price)", `{id: s, type: transform, op: derived, outputColumn: out, params: {expression: 'parse_number(price)'}}`},
		{"fallback filter: contains via split", `{id: s, type: transform, op: filter_rows, params: {expression: 'split(email, "@") == "User1"'}}`},
	}
	for i, c := range cases {
		recipe := fmt.Sprintf("version: workflow.v1\nname: Expression cost %d\ninputs:\n  - id: main\nsteps:\n  - %s\n", i, c.step)
		out := filepath.Join(dir, fmt.Sprintf("out-%d.csv", i))
		start := time.Now()
		result, err := s.RunHeadless(t.Context(), recipe, input, out)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		t.Logf("%-42s %9s  (%s, %d rows out)", c.name, time.Since(start).Round(time.Millisecond), result.Run.Status, result.Run.Metrics.RowsOut)
	}
}
