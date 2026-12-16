package binding

import (
	"fmt"
	"math/rand/v2"
	"os"
	"reflect"
	"strconv"
	"testing"

	"datamancer/src/backend/domain"
)

func TestBindingProperties(t *testing.T) {
	seed := uint64(131)
	if raw := os.Getenv("DATAMANCER_TEST_SEED"); raw != "" {
		var err error
		seed, err = strconv.ParseUint(raw, 10, 32)
		if err != nil {
			t.Fatalf("DATAMANCER_TEST_SEED: %v", err)
		}
	}
	t.Logf("replay with DATAMANCER_TEST_SEED=%d", seed)
	rng := rand.New(rand.NewPCG(seed, 0))
	for range 160 {
		checkBindingProperties(t, rng.Uint64())
		checkNullRateThreshold(t, rng)
	}
}

// Integer cross-multiplication is exact for these deliberately small counts.
func checkNullRateThreshold(t *testing.T, rng *rand.Rand) {
	t.Helper()
	beforeRows, afterRows := int64(10*(1+rng.IntN(50))), int64(10*(1+rng.IntN(50)))
	tenths := int64(1 + rng.IntN(8))
	beforeNulls := beforeRows * tenths / 10
	afterNulls := afterRows*(tenths+1)/10 + int64(rng.IntN(3)-1)
	before := &domain.InputStats{Rows: beforeRows, Columns: []domain.ColumnStats{{Name: "value", Nulls: beforeNulls}}}
	after := &domain.InputStats{Rows: afterRows, Columns: []domain.ColumnStats{{Name: "value", Nulls: afterNulls}}}
	want := 10*(afterNulls*beforeRows-beforeNulls*afterRows) > beforeRows*afterRows
	got := false
	for _, warning := range CompareStats(before, after) {
		got = got || warning.Kind == domain.DriftKindNullRateChange
	}
	if got != want {
		t.Fatalf("null-rate drift from %d/%d to %d/%d: got %v, want %v", beforeNulls, beforeRows, afterNulls, afterRows, got, want)
	}
}

func FuzzBindingProperties(f *testing.F) {
	for _, seed := range []uint64{0, 1, 42, 153} {
		f.Add(seed)
	}
	f.Fuzz(checkBindingProperties)
}

func checkBindingProperties(t *testing.T, seed uint64) {
	t.Helper()
	rng := rand.New(rand.NewPCG(seed, 1))
	n := 2 + rng.IntN(8)
	contract := domain.InputContract{ID: "main"}
	actual := domain.Dataset{ID: "generated"}
	for i := range n {
		name := fmt.Sprintf("field%d", i)
		typ := []domain.ColumnType{domain.ColumnTypeString, domain.ColumnTypeInteger, domain.ColumnTypeFloat}[rng.IntN(3)]
		contract.Schema = append(contract.Schema, domain.ColumnContract{Name: name, Type: typ, Required: true})
		actual.Columns = append(actual.Columns, domain.Column{Name: name, Type: typ})
	}
	original := Match(contract, &actual)
	if original.Status != domain.BindingStatusReady || len(original.ColumnMappings) != n {
		t.Fatalf("case seed %d: exact schema must be ready: %+v", seed, original)
	}
	for i, mapping := range original.ColumnMappings {
		if mapping.ActualName != contract.Schema[i].Name || mapping.ExpectedName != contract.Schema[i].Name || mapping.Missing || mapping.TypeMismatch {
			t.Fatalf("case seed %d: incorrect exact mapping: %+v", seed, mapping)
		}
	}
	rng.Shuffle(n, func(i, j int) { actual.Columns[i], actual.Columns[j] = actual.Columns[j], actual.Columns[i] })
	shuffled := Match(contract, &actual)
	if !reflect.DeepEqual(original.ColumnMappings, shuffled.ColumnMappings) || shuffled.Status != original.Status {
		t.Fatalf("case seed %d: column order changed binding: %+v vs %+v", seed, original, shuffled)
	}
	rejected := Match(contract, &domain.Dataset{ID: actual.ID, Columns: actual.Columns[1:]})
	if rejected.Status == domain.BindingStatusReady {
		t.Fatalf("case seed %d: missing required exact match silently bound: %+v", seed, rejected)
	}

	// Distinct contract columns share an alias for a single source field.
	// The binding may propose mappings, but it must never accept a collision.
	for i := range contract.Schema[:2] {
		contract.Schema[i].Aliases = []string{"shared_alias"}
		contract.Schema[i].Type = domain.ColumnTypeString
	}
	actual.Columns = []domain.Column{{Name: "shared_alias", Type: domain.ColumnTypeString}}
	for _, field := range contract.Schema[2:] {
		actual.Columns = append(actual.Columns, domain.Column{Name: field.Name, Type: field.Type})
	}
	collision := Match(contract, &actual)
	if collision.Status != domain.BindingStatusBlocked {
		t.Fatalf("case seed %d: source alias collision must be blocked: %+v", seed, collision)
	}
}
