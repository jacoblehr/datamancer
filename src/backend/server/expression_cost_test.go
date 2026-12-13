package server

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// TestSQLExpressionCost smoke-tests the timing recipes on a small input by
// default. Set REFINERY_BENCH_ROWS for an end-to-end measurement:
//
//	REFINERY_BENCH_ROWS=20000000 go test ./src/backend/server -run '^TestSQLExpressionCost$' -count=1 -v -timeout 1h
//
// Times include CSV import and output. The derived trim replaces email in
// place, so its timing can be compared with the dedicated trim operation.
func TestSQLExpressionCost(t *testing.T) {
	rows := 8
	if raw := os.Getenv("REFINERY_BENCH_ROWS"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			t.Fatalf("REFINERY_BENCH_ROWS must be a positive integer; got %q", raw)
		}
		rows = n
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

	cases := []struct {
		name, step string
		wantRows   int
	}{
		{"dedicated trim", `{id: s, type: transform, column: email, op: trim}`, rows},
		{"derived trim", `{id: s, type: transform, op: derived, outputColumn: email, params: {lang: sql, expression: "trim(email)"}}`, rows},
		{"derived case", `{id: s, type: transform, op: derived, outputColumn: out, params: {lang: sql, expression: "CASE WHEN region = 'North' THEN 'n' ELSE 'other' END"}}`, rows},
		{"derived split", `{id: s, type: transform, op: derived, outputColumn: out, params: {lang: sql, expression: "split_part(email, '@', 1)"}}`, rows},
		{"derived numeric cast", `{id: s, type: transform, op: derived, outputColumn: out, params: {lang: sql, expression: "TRY_CAST(substr(price, 2) AS DOUBLE)"}}`, rows},
		{"filter by region", `{id: s, type: transform, op: filter_rows, params: {lang: sql, expression: "region = 'North'"}}`, (rows-1)/4 + 1},
	}
	for i, c := range cases {
		recipe := fmt.Sprintf("version: workflow.v1\nname: Expression cost %d\ninputs:\n  - id: main\nsteps:\n  - %s\n", i, c.step)
		out := filepath.Join(dir, fmt.Sprintf("out-%d.csv", i))
		start := time.Now()
		result, err := s.RunHeadless(t.Context(), recipe, input, out)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := result.Run.Metrics.RowsOut; int64(got) != int64(c.wantRows) {
			t.Fatalf("%s: got %d output rows, want %d", c.name, got, c.wantRows)
		}
		t.Logf("%-24s %9s  (%s, %d rows out)", c.name, time.Since(start).Round(time.Millisecond), result.Run.Status, result.Run.Metrics.RowsOut)
		if err := os.Remove(out); err != nil {
			t.Fatal(err)
		}
	}
}
