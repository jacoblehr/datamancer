package duckdb

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"refinery/src/backend/domain"
	"refinery/src/backend/transform"
)

func envInt(name string, fallback int) int {
	if n, err := strconv.Atoi(os.Getenv(name)); err == nil && n > 0 {
		return n
	}
	return fallback
}

// TestGeneratedTransformParity generates random tables and column transforms
// and requires the DuckDB SQL and the in-memory Go engine (the parity oracle)
// to agree. It extends the hand-written table in
// TestSnapshotTransformsAgreeWithGo. Set REFINERY_TEST_SEED to replay and
// REFINERY_PROPERTY_RUNS to change the number of generated tables.
func TestGeneratedTransformParity(t *testing.T) {
	seed := uint64(envInt("REFINERY_TEST_SEED", 131))
	runs := envInt("REFINERY_PROPERTY_RUNS", 25)
	s := openTestStore(t)
	ctx := t.Context()
	pieces := []string{"a", "B", "o", "'", `"`, " ", "\t", "\u00a0", "ß", "İ", "Σ", "é", "e\u0301", "@", ".", "|", "1", "yes", "no", "true", "0", "x@y.com", "ÄB"}
	randomText := func(rng *rand.Rand) any {
		if rng.IntN(6) == 0 {
			return nil
		}
		var b strings.Builder
		for range rng.IntN(6) {
			b.WriteString(pieces[rng.IntN(len(pieces))])
		}
		return b.String()
	}
	patterns := []string{`[a-z]+`, `\d+`, `^a`, `o|e`, `\s+`, `[A-Z]`}
	filters := []string{`is_blank(a)`, `contains(a, "a")`, `starts_with(b, "x")`, `is_valid_email(b)`, `lower(a) == "b"`, `a == b`}
	specs := func(rng *rand.Rand) []domain.TransformSpec {
		return []domain.TransformSpec{
			{Column: "a", Op: domain.OpTrim},
			{Column: "a", Op: domain.OpLowerCase},
			{Column: "b", Op: domain.OpUpperCase, OutputColumn: "up"},
			{Columns: []string{"a", "b"}, Op: domain.OpLowerCase},
			{Column: "a", Op: domain.OpReplace, Params: map[string]any{"from": pieces[rng.IntN(len(pieces))], "to": pieces[rng.IntN(len(pieces))]}},
			{Column: "a", Op: domain.OpFill, Params: map[string]any{"value": pieces[rng.IntN(len(pieces))]}},
			{Column: "b", Op: domain.OpValidateEmail},
			{Column: "b", Op: domain.OpExtractDomain},
			{Column: "a", Op: domain.OpParseBoolean},
			{Op: domain.OpSliceRows, Params: map[string]any{"start": float64(rng.IntN(6)), "count": float64(rng.IntN(6))}},
			{Op: domain.OpDedupRows, Params: map[string]any{"columns": []any{"b"}}},
			{Op: domain.OpDedupRows, Params: map[string]any{"columns": []any{"a", "b"}, "keep": "last"}},
			{Column: "a", Op: domain.OpTitleCase},
			{Column: "a", Op: domain.OpSplit, Params: map[string]any{"sep": pieces[rng.IntN(len(pieces))], "index": float64(rng.IntN(3))}},
			{Column: "a", Op: domain.OpExtractRegex, Params: map[string]any{"pattern": patterns[rng.IntN(len(patterns))]}},
			{Column: "a", Op: domain.OpValidateRegex, Params: map[string]any{"pattern": patterns[rng.IntN(len(patterns))]}},
			{Column: "b", Op: domain.OpValidateURL},
			{Column: "a", Op: domain.OpParseNumber},
			{Column: "a", Op: domain.OpParseCurrency},
			{Op: domain.OpSortRows, Params: map[string]any{"column": "a", "direction": "asc"}},
			{Op: domain.OpSortRows, Params: map[string]any{"column": "b", "direction": "desc"}},
			{Op: domain.OpFilterRows, Params: map[string]any{"expression": filters[rng.IntN(len(filters))]}},
			{Op: domain.OpFilterRows, Params: map[string]any{"expression": filters[rng.IntN(len(filters))], "mode": "remove"}},
			{Op: domain.OpDerived, OutputColumn: "d", Params: map[string]any{"expression": filters[rng.IntN(len(filters))]}},
		}
	}
	for run := range runs {
		rng := rand.New(rand.NewPCG(seed, uint64(run)))
		table := fmt.Sprintf("gen_%d", run)
		if err := s.ExecSQL(ctx, `CREATE TABLE `+table+` (a VARCHAR, b VARCHAR)`); err != nil {
			t.Fatal(err)
		}
		for range 1 + rng.IntN(12) {
			if _, err := s.DB().ExecContext(ctx, `INSERT INTO `+table+` VALUES (?, ?)`, randomText(rng), randomText(rng)); err != nil {
				t.Fatal(err)
			}
		}
		path := filepath.Join(t.TempDir(), "gen.parquet")
		if err := s.SnapshotParquet(ctx, table, path); err != nil {
			t.Fatal(err)
		}
		ds, err := s.LoadRows(ctx, table, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range specs(rng) {
			query, err := s.TransformQuery(ctx, path, ds.Columns, spec, ds.RowCount)
			if err != nil {
				t.Fatalf("seed %d run %d %s: %v", seed, run, spec.Op, err)
			}
			if err := s.CreateViewAs(ctx, "gen_result", query); err != nil {
				t.Fatalf("seed %d run %d %s: %v", seed, run, spec.Op, err)
			}
			got, err := s.LoadRows(ctx, "gen_result", 0)
			if err != nil {
				t.Fatal(err)
			}
			want, err := transform.Apply(ds, spec)
			if err != nil {
				t.Fatal(err)
			}
			// An empty result is a nil slice in one engine and [] in the other.
			if len(got.Rows) != len(want.Rows) || (len(got.Rows) > 0 && jsonText(got.Rows) != jsonText(want.Rows)) {
				t.Fatalf("seed %d run %d %s %s\ninput %s\nSQL %s\nGo  %s", seed, run, spec.Op, jsonText(spec.Params), jsonText(ds.Rows), jsonText(got.Rows), jsonText(want.Rows))
			}
		}
	}
}
