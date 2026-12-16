package duckdb

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"reflect"
	"sort"
	"strings"
	"testing"

	"datamancer/src/backend/domain"
)

// Join, union and aggregate run only in SQL (the Go engine passes them
// through), so there is no Go twin to compare against. These properties check
// the SQL against small reference models written from the documented
// semantics in combineSQL and aggregateSQL. Replay with DATAMANCER_TEST_SEED.

type cell = *int

func genCells(rng *rand.Rand, n int, nullChance int) []cell {
	out := make([]cell, n)
	for i := range out {
		if rng.IntN(nullChance) != 0 {
			v := rng.IntN(5) - 1 // small domain forces duplicates, zero and negatives
			out[i] = &v
		}
	}
	return out
}

func sqlValues(cols ...[]cell) string {
	var rows []string
	for i := range cols[0] {
		var parts []string
		for _, col := range cols {
			if col[i] == nil {
				parts = append(parts, "NULL")
			} else {
				parts = append(parts, fmt.Sprint(*col[i]))
			}
		}
		rows = append(rows, "("+strings.Join(parts, ", ")+")")
	}
	return strings.Join(rows, ", ")
}

func val(c cell) any {
	if c == nil {
		return nil
	}
	return float64(*c)
}

// normalize turns engine output and expected rows into comparable JSON values.
func normalize(t *testing.T, rows any) any {
	t.Helper()
	data, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestGeneratedJoinUnionAggregateMatchReferenceModels(t *testing.T) {
	seed := uint64(envInt("DATAMANCER_TEST_SEED", 131))
	runs := envInt("DATAMANCER_PROPERTY_RUNS", 25)
	s := openTestStore(t)
	ctx := t.Context()
	for run := range runs {
		rng := rand.New(rand.NewPCG(seed, uint64(run)+1<<32))
		ln, rn := 1+rng.IntN(8), 1+rng.IntN(8)
		lk, lv := genCells(rng, ln, 4), genCells(rng, ln, 4)
		rk, rw := genCells(rng, rn, 4), genCells(rng, rn, 4)
		left := snapshotOf(t, s, fmt.Sprintf("pl_%d", run), "SELECT CAST(k AS INTEGER) AS k, CAST(v AS INTEGER) AS v FROM (VALUES "+sqlValues(lk, lv)+") t(k, v)")
		right := snapshotOf(t, s, fmt.Sprintf("pr_%d", run), "SELECT CAST(k AS INTEGER) AS k, CAST(w AS INTEGER) AS w FROM (VALUES "+sqlValues(rk, rw)+") t(k, w)")
		resolve := func(string) (*domain.Dataset, error) { return right, nil }
		exec := func(spec domain.TransformSpec) []domain.Row {
			t.Helper()
			query, cleanup, err := s.TransformRelation(ctx, left, spec, resolve)
			if err != nil {
				t.Fatalf("seed %d run %d %s: %v", seed, run, spec.Op, err)
			}
			defer cleanup()
			if err := s.CreateViewAs(ctx, "prop_out", query); err != nil {
				t.Fatalf("seed %d run %d %s: %v\n%s", seed, run, spec.Op, err, query)
			}
			got, err := s.LoadRows(ctx, "prop_out", 0)
			if err != nil {
				t.Fatal(err)
			}
			return got.Rows
		}
		check := func(name string, got []domain.Row, want []map[string]any) {
			t.Helper()
			if want == nil {
				want = []map[string]any{}
			}
			if got == nil {
				got = []domain.Row{}
			}
			if !reflect.DeepEqual(normalize(t, got), normalize(t, want)) {
				t.Fatalf("seed %d run %d %s\nleft  k=%s v=%s\nright k=%s w=%s\nSQL  %s\nwant %s", seed, run, name,
					jsonText(lk), jsonText(lv), jsonText(rk), jsonText(rw), jsonText(got), jsonText(want))
			}
		}

		// Join: input order, then reference order; NULL keys never match.
		for _, how := range []string{"inner", "left"} {
			var want []map[string]any
			for i := range ln {
				matched := false
				for j := range rn {
					if lk[i] != nil && rk[j] != nil && *lk[i] == *rk[j] {
						matched = true
						want = append(want, map[string]any{"k": val(lk[i]), "v": val(lv[i]), "w": val(rw[j])})
					}
				}
				if !matched && how == "left" {
					want = append(want, map[string]any{"k": val(lk[i]), "v": val(lv[i]), "w": nil})
				}
			}
			check("join "+how, exec(domain.TransformSpec{Op: domain.OpJoin, Params: map[string]any{"dataset": "r", "on": []any{"k"}, "how": how, "matches": "many"}}), want)
		}

		// Union by name: input rows, then reference rows; missing columns are NULL.
		var union []map[string]any
		for i := range ln {
			union = append(union, map[string]any{"k": val(lk[i]), "v": val(lv[i]), "w": nil})
		}
		for j := range rn {
			union = append(union, map[string]any{"k": val(rk[j]), "v": nil, "w": val(rw[j])})
		}
		check("union", exec(domain.TransformSpec{Op: domain.OpUnion, Params: map[string]any{"dataset": "r"}}), union)

		// Aggregate: one row per key (NULL is its own group, sorted last).
		type group struct {
			key    cell
			values []cell
		}
		var groups []*group
		find := func(k cell) *group {
			for _, g := range groups {
				if (g.key == nil) == (k == nil) && (k == nil || *g.key == *k) {
					return g
				}
			}
			g := &group{key: k}
			groups = append(groups, g)
			return g
		}
		for i := range ln {
			g := find(lk[i])
			g.values = append(g.values, lv[i])
		}
		sort.SliceStable(groups, func(a, b int) bool {
			ka, kb := groups[a].key, groups[b].key
			if ka == nil || kb == nil {
				return ka != nil && kb == nil
			}
			return *ka < *kb
		})
		var aggregated []map[string]any
		for _, g := range groups {
			row := map[string]any{"k": val(g.key), "n": float64(len(g.values))}
			distinct := map[int]bool{}
			var nonNull []int
			for _, v := range g.values {
				if v != nil {
					distinct[*v] = true
					nonNull = append(nonNull, *v)
				}
			}
			row["cnt"], row["dst"] = float64(len(nonNull)), float64(len(distinct))
			row["sum"], row["avg"], row["min"], row["max"] = nil, nil, nil, nil
			if len(nonNull) > 0 {
				sum, lo, hi := 0, nonNull[0], nonNull[0]
				for _, v := range nonNull {
					sum += v
					lo, hi = min(lo, v), max(hi, v)
				}
				row["sum"], row["min"], row["max"] = float64(sum), float64(lo), float64(hi)
				row["avg"] = float64(sum) / float64(len(nonNull))
			}
			aggregated = append(aggregated, row)
		}
		agg := func(fn, column, as string) map[string]any {
			item := map[string]any{"fn": fn, "as": as}
			if column != "" {
				item["column"] = column
			}
			return item
		}
		check("aggregate", exec(domain.TransformSpec{Op: domain.OpAggregate, Params: map[string]any{
			"groupBy": []any{"k"},
			"aggregations": []any{agg("count", "", "n"), agg("count", "v", "cnt"), agg("count_distinct", "v", "dst"),
				agg("sum", "v", "sum"), agg("avg", "v", "avg"), agg("min", "v", "min"), agg("max", "v", "max")},
		}}), aggregated)
	}
}
