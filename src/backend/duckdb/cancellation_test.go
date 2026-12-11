package duckdb

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestDeadlineInterruptsAnActiveQuery(t *testing.T) {
	s := openTestStore(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	err := s.ExecSQL(ctx, "SELECT sum(sin(i)) FROM range(1000000000) values_table(i)")
	if err == nil || !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.Fatalf("active query did not honor deadline: %v", err)
	}
	if err := s.ExecSQL(t.Context(), "SELECT 1"); err != nil {
		t.Fatalf("connection poisoned after cancellation: %v", err)
	}
}
