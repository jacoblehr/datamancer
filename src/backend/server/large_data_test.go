package server

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/duckdb"
)

// largeDataRecipe exercises the blocking operators that spill: a full sort,
// a deduplication and a group-by, after two row-wise text steps.
const largeDataRecipe = `version: workflow.v1
name: Large data envelope
inputs:
  - id: main
    columns:
      - {name: id, type: integer, required: true}
      - {name: customer, type: string, required: true}
      - {name: email, type: string, required: true}
      - {name: region, type: string, required: true}
      - {name: amount, type: float, required: true}
steps:
  - {id: trim, type: transform, column: customer, op: trim}
  - {id: lower, type: transform, column: email, op: lowercase}
  - {id: sort, type: transform, op: sort_rows, params: {column: amount, direction: desc}}
  - {id: dedup, type: transform, op: dedup_rows, params: {columns: [email], keep: first}}
  - id: rollup
    type: transform
    op: aggregate
    params:
      groupBy: [region]
      aggregations:
        - {fn: count, as: customers}
        - {fn: sum, column: amount, as: revenue}
`

// TestLargeDataEnvelope runs a headless recipe over a generated CSV and logs
// the size and timings. It is opt-in, for a release machine:
//
//	DATAMANCER_BENCH_ROWS=50000000 go test ./src/backend/server -run LargeDataEnvelope -v -timeout 2h
//
// (`make bench-large` runs it with 20M rows, about 1.4 GB of CSV.)
func TestLargeDataEnvelope(t *testing.T) {
	rows, _ := strconv.Atoi(os.Getenv("DATAMANCER_BENCH_ROWS"))
	if rows <= 0 {
		t.Skip("set DATAMANCER_BENCH_ROWS to run the large-data benchmark")
	}
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "data"), 0700); err != nil {
		t.Fatal(err)
	}
	s, _ := lifecycleServer(t, filepath.Join(dir, "data", "datamancer.db"))
	t.Logf("engine budget: %s", s.duckDB.Budget())

	input := filepath.Join(dir, "input.csv")
	start := time.Now()
	generate := fmt.Sprintf(`COPY (SELECT i AS id,
	    '  Customer ' || (i %% 1000003) || '  ' AS customer,
	    'User' || (i %% 5000011) || '@Example.COM' AS email,
	    ['North', 'South', 'East', 'West'][1 + (i %% 4)] AS region,
	    round(((i * 7919) %% 100000) / 100.0, 2) AS amount
	  FROM range(%d) t(i)) TO %s (HEADER, DELIMITER ',')`, rows, sqlLiteral(input))
	if err := s.duckDB.ExecSQL(t.Context(), generate); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(input)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("generated %d rows, %.2f GB CSV in %s", rows, float64(info.Size())/1e9, time.Since(start).Round(time.Millisecond))

	out := filepath.Join(dir, "out.csv")
	start = time.Now()
	result, err := s.RunHeadless(t.Context(), largeDataRecipe, input, out)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("headless run (import, 5 steps, export): %s, run %s", time.Since(start).Round(time.Millisecond), result.Run.Status)
	for _, m := range result.Run.StepMetrics {
		t.Logf("  step %-7s rows %d -> %d", m.StepID, m.RowsIn, m.RowsOut)
	}

	// Grid queries over the whole snapshot: search, filter and sort.
	snapshot := filepath.Join(dir, "input.parquet")
	if err := s.duckDB.ExecSQL(t.Context(), "COPY (SELECT * FROM read_csv_auto("+sqlLiteral(input)+")) TO "+sqlLiteral(snapshot)+" (FORMAT PARQUET)"); err != nil {
		t.Fatal(err)
	}
	cols := []domain.Column{{Name: "id", Type: domain.ColumnTypeInteger}, {Name: "customer"}, {Name: "email"}, {Name: "region"}, {Name: "amount", Type: domain.ColumnTypeFloat}}
	for name, q := range map[string]duckdb.GridQuery{
		"search":      {Search: "user4242@", Limit: 100},
		"filter":      {Filters: []duckdb.GridFilter{{Column: "amount", Condition: ">= 999"}}, Limit: 100},
		"sort (desc)": {SortCol: "amount", SortDir: "desc", Limit: 100},
	} {
		start = time.Now()
		page, err := s.duckDB.QueryGridPage(t.Context(), snapshot, cols, q, maxGoValueBytes)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("grid %-11s %9d matches in %s", name, page.Total, time.Since(start).Round(time.Millisecond))
	}
}

func sqlLiteral(s string) string {
	b := []byte{'\''}
	for i := 0; i < len(s); i++ {
		if s[i] == '\'' {
			b = append(b, '\'')
		}
		b = append(b, s[i])
	}
	return string(append(b, '\''))
}
