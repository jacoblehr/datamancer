package duckdb

import (
	"context"
	"testing"
)

func TestParseByteSize(t *testing.T) {
	for in, want := range map[string]int64{"512MB": 512 * mib, "2GiB": 2 * gib, "1gb": gib, "4096": 4096, " 3 GB ": 3 * gib} {
		if got, err := ParseByteSize(in); err != nil || got != want {
			t.Errorf("%q = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "0", "-1GB", "2.5GB", "lots", "8388608TiB", "9223372036854775807MB"} {
		if _, err := ParseByteSize(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestDefaultBudgetStaysInBounds(t *testing.T) {
	b := DefaultBudget(t.TempDir())
	if b.MemoryBytes < minMemory || b.MemoryBytes > maxMemory || b.Threads < 2 || b.Threads > 8 ||
		b.SpillBytes < minSpill || b.SpillBytes > maxSpill {
		t.Fatalf("budget out of bounds: %s", b)
	}
}

func TestBudgetFromEnvOverridesAndRejects(t *testing.T) {
	base := Budget{MemoryBytes: minMemory, Threads: 2, SpillBytes: minSpill}
	env := map[string]string{"DATAMANCER_DUCKDB_MEMORY": "1GB", "DATAMANCER_DUCKDB_THREADS": "3", "DATAMANCER_DUCKDB_SPILL": "10GB"}
	b, err := BudgetFromEnv(base, func(k string) string { return env[k] })
	if err != nil || b != (Budget{MemoryBytes: gib, Threads: 3, SpillBytes: 10 * gib}) {
		t.Fatalf("overrides: %s, %v", b, err)
	}
	env = map[string]string{"DATAMANCER_DUCKDB_THREADS": "zero"}
	if b, err := BudgetFromEnv(base, func(k string) string { return env[k] }); err == nil || b != base {
		t.Fatalf("invalid override applied: %s, %v", b, err)
	}
}

func TestStoreAppliesBudget(t *testing.T) {
	t.Setenv("DATAMANCER_DUCKDB_MEMORY", "300MB")
	t.Setenv("DATAMANCER_DUCKDB_THREADS", "3")
	s := openTestStore(t)
	var threads int64
	var memory string
	if err := s.db.QueryRowContext(context.Background(), "SELECT current_setting('threads'), current_setting('memory_limit')").Scan(&threads, &memory); err != nil {
		t.Fatal(err)
	}
	if threads != 3 || memory != "300.0 MiB" || s.Budget().MemoryBytes != 300*mib {
		t.Fatalf("threads %d memory %q budget %s", threads, memory, s.Budget())
	}
}
