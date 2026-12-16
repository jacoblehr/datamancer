package duckdb

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"datamancer/src/backend/sysinfo"
)

// Budget is the cooperative resource limit applied to every DuckDB
// connection the backend opens: the shared engine and each SQL step sandbox.
// It is derived from the host (see DefaultBudget) and can be overridden with
// DATAMANCER_DUCKDB_MEMORY, DATAMANCER_DUCKDB_THREADS and DATAMANCER_DUCKDB_SPILL.
type Budget struct {
	MemoryBytes int64
	Threads     int
	SpillBytes  int64
}

const (
	mib = int64(1) << 20
	gib = int64(1) << 30

	minMemory = 256 * mib
	maxMemory = 8 * gib
	minSpill  = 1 * gib
	maxSpill  = 64 * gib
)

// DefaultBudget sizes the engine for the host: a quarter of physical memory
// (256 MiB–8 GiB), half the CPUs (2–8 threads) and half the free space under
// spillDir (1–64 GiB). Unknown values fall back to the minimums.
func DefaultBudget(spillDir string) Budget {
	b := Budget{MemoryBytes: minMemory, Threads: 2, SpillBytes: minSpill}
	if total, err := sysinfo.TotalMemoryBytes(); err == nil && total > 0 {
		b.MemoryBytes = clamp(total/4, minMemory, maxMemory)
	}
	b.Threads = int(clamp(int64(runtime.NumCPU()/2), 2, 8))
	if spillDir == "" {
		spillDir = os.TempDir()
	}
	if free, err := sysinfo.FreeDiskBytes(spillDir); err == nil && free > 0 {
		b.SpillBytes = clamp(free/2, minSpill, maxSpill)
	}
	return b
}

// BudgetFromEnv applies the DATAMANCER_DUCKDB_* overrides to base.
func BudgetFromEnv(base Budget, getenv func(string) string) (Budget, error) {
	b := base
	if v := strings.TrimSpace(getenv("DATAMANCER_DUCKDB_MEMORY")); v != "" {
		n, err := ParseByteSize(v)
		if err != nil {
			return base, fmt.Errorf("DATAMANCER_DUCKDB_MEMORY: %w", err)
		}
		b.MemoryBytes = n
	}
	if v := strings.TrimSpace(getenv("DATAMANCER_DUCKDB_THREADS")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return base, fmt.Errorf("DATAMANCER_DUCKDB_THREADS: want a positive integer, got %q", v)
		}
		b.Threads = n
	}
	if v := strings.TrimSpace(getenv("DATAMANCER_DUCKDB_SPILL")); v != "" {
		n, err := ParseByteSize(v)
		if err != nil {
			return base, fmt.Errorf("DATAMANCER_DUCKDB_SPILL: %w", err)
		}
		b.SpillBytes = n
	}
	return b, nil
}

// HostBudget is DefaultBudget with environment overrides; an invalid
// override is reported and ignored.
func HostBudget(spillDir string) (Budget, error) {
	return BudgetFromEnv(DefaultBudget(spillDir), os.Getenv)
}

var byteSize = regexp.MustCompile(`(?i)^(\d+)\s*(b|kb|kib|mb|mib|gb|gib|tb|tib)?$`)

// ParseByteSize parses sizes such as "512MB", "2GiB" or "1073741824".
// Decimal and binary suffixes are both treated as powers of 1024.
func ParseByteSize(s string) (int64, error) {
	m := byteSize.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0, fmt.Errorf("want a size such as 512MB or 4GB, got %q", s)
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("want a positive size, got %q", s)
	}
	unit := map[string]int64{"": 1, "b": 1, "kb": 1 << 10, "kib": 1 << 10, "mb": mib, "mib": mib,
		"gb": gib, "gib": gib, "tb": gib << 10, "tib": gib << 10}[strings.ToLower(m[2])]
	if n > math.MaxInt64/unit {
		return 0, fmt.Errorf("size exceeds %d bytes, got %q", int64(math.MaxInt64), s)
	}
	return n * unit, nil
}

// settings returns the SET statements for b, with spill files in tempDir.
func (b Budget) settings(tempDir string) []string {
	return []string{
		fmt.Sprintf("SET memory_limit = '%dB'", max(b.MemoryBytes, mib)),
		fmt.Sprintf("SET threads = %d", max(b.Threads, 1)),
		"SET temp_directory = " + quoteLiteral(tempDir),
		fmt.Sprintf("SET max_temp_directory_size = '%dB'", max(b.SpillBytes, mib)),
	}
}

// String describes b for logs.
func (b Budget) String() string {
	return fmt.Sprintf("memory %d MiB, %d threads, spill %d MiB", b.MemoryBytes/mib, b.Threads, b.SpillBytes/mib)
}

func clamp(v, lo, hi int64) int64 { return min(max(v, lo), hi) }
