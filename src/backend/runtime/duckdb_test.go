package runtime_test

import (
	"context"
	"encoding/json"
	"testing"

	"refinery/src/backend/domain"
	"refinery/src/backend/duckdb"
	"refinery/src/backend/runtime"
)

// openTestDuckDB opens an in-memory DuckDB instance for testing.
func openTestDuckDB(t *testing.T) *duckdb.Store {
	t.Helper()
	store, err := duckdb.Open("")
	if err != nil {
		t.Fatalf("open test duckdb: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

// sqlNode builds a *domain.Node with a SQLTransformSpec.
func sqlNode(t *testing.T, spec domain.SQLTransformSpec) *domain.Node {
	t.Helper()
	b, err := json.Marshal(spec)
	if err != nil {
		t.Fatalf("marshal spec: %v", err)
	}
	return &domain.Node{
		ID:       "test-node-1",
		Runtime:  domain.RuntimeDuckDB,
		SpecJSON: b,
	}
}

// ── Kind ─────────────────────────────────────────────────────────────────────

func TestDuckDBAdapterKind(t *testing.T) {
	a := runtime.NewDuckDBAdapter(openTestDuckDB(t))
	if a.Kind() != "duckdb" {
		t.Errorf("expected kind=duckdb, got %q", a.Kind())
	}
}

// ── Validate ─────────────────────────────────────────────────────────────────

func TestDuckDBValidateEmptySQL(t *testing.T) {
	a := runtime.NewDuckDBAdapter(openTestDuckDB(t))
	result, err := a.Validate(context.Background(), &runtime.ValidationRequest{
		Node: sqlNode(t, domain.SQLTransformSpec{SQL: ""}),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Valid {
		t.Error("expected invalid for empty SQL")
	}
	if len(result.Errors) == 0 {
		t.Error("expected at least one error message")
	}
}

func TestDuckDBValidateNonSelectSQL(t *testing.T) {
	a := runtime.NewDuckDBAdapter(openTestDuckDB(t))
	for _, badSQL := range []string{
		"INSERT INTO t VALUES (1)",
		"DROP TABLE t",
		"UPDATE t SET a=1",
		"DELETE FROM t",
		"CREATE TABLE t (id INT)",
	} {
		result, err := a.Validate(context.Background(), &runtime.ValidationRequest{
			Node: sqlNode(t, domain.SQLTransformSpec{SQL: badSQL}),
		})
		if err != nil {
			t.Fatalf("%q: unexpected error: %v", badSQL, err)
		}
		if result.Valid {
			t.Errorf("%q: expected invalid for non-SELECT SQL", badSQL)
		}
	}
}

func TestDuckDBValidateValidSelectSQL(t *testing.T) {
	a := runtime.NewDuckDBAdapter(openTestDuckDB(t))
	for _, sql := range []string{
		"SELECT 1",
		"select id FROM t",
		"  SELECT * FROM t WHERE id > 0",
	} {
		result, err := a.Validate(context.Background(), &runtime.ValidationRequest{
			Node: sqlNode(t, domain.SQLTransformSpec{SQL: sql}),
		})
		if err != nil {
			t.Fatalf("%q: unexpected error: %v", sql, err)
		}
		if !result.Valid {
			t.Errorf("%q: expected valid, errors: %v", sql, result.Errors)
		}
	}
}

// ── Plan ─────────────────────────────────────────────────────────────────────

func TestDuckDBPlanCacheKeyDependsOnSQL(t *testing.T) {
	a := runtime.NewDuckDBAdapter(openTestDuckDB(t))

	plan1, err := a.Plan(context.Background(), &runtime.PlanRequest{
		Node: sqlNode(t, domain.SQLTransformSpec{SQL: "SELECT 1"}),
	})
	if err != nil {
		t.Fatalf("plan1: %v", err)
	}
	plan2, err := a.Plan(context.Background(), &runtime.PlanRequest{
		Node: sqlNode(t, domain.SQLTransformSpec{SQL: "SELECT 2"}),
	})
	if err != nil {
		t.Fatalf("plan2: %v", err)
	}

	if plan1.CacheKey == plan2.CacheKey {
		t.Error("different SQL should produce different cache keys")
	}
}

func TestDuckDBPlanCacheKeyStable(t *testing.T) {
	a := runtime.NewDuckDBAdapter(openTestDuckDB(t))
	spec := domain.SQLTransformSpec{SQL: "SELECT * FROM t"}

	plan1, _ := a.Plan(context.Background(), &runtime.PlanRequest{Node: sqlNode(t, spec)})
	plan2, _ := a.Plan(context.Background(), &runtime.PlanRequest{Node: sqlNode(t, spec)})

	if plan1.CacheKey != plan2.CacheKey {
		t.Error("same SQL should produce same cache key")
	}
}

func TestDuckDBPlanCacheKeyDependsOnUpstream(t *testing.T) {
	a := runtime.NewDuckDBAdapter(openTestDuckDB(t))
	spec := domain.SQLTransformSpec{SQL: "SELECT * FROM t"}

	plan1, _ := a.Plan(context.Background(), &runtime.PlanRequest{
		Node:              sqlNode(t, spec),
		UpstreamCacheKeys: []string{"upstream-v1"},
	})
	plan2, _ := a.Plan(context.Background(), &runtime.PlanRequest{
		Node:              sqlNode(t, spec),
		UpstreamCacheKeys: []string{"upstream-v2"},
	})

	if plan1.CacheKey == plan2.CacheKey {
		t.Error("different upstream keys should produce different cache keys")
	}
}

// ── Preview ───────────────────────────────────────────────────────────────────

func TestDuckDBPreviewSelectLiteral(t *testing.T) {
	a := runtime.NewDuckDBAdapter(openTestDuckDB(t))
	result, err := a.Preview(context.Background(), &runtime.PreviewRequest{
		Node:     sqlNode(t, domain.SQLTransformSpec{SQL: "SELECT 42 AS answer"}),
		RowLimit: 10,
	})
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if len(result.Rows) != 1 {
		t.Fatalf("expected 1 row, got %d", len(result.Rows))
	}
	if len(result.Columns) == 0 {
		t.Error("expected columns to be non-empty")
	}
}

func TestDuckDBPreviewRespectsRowLimit(t *testing.T) {
	a := runtime.NewDuckDBAdapter(openTestDuckDB(t))
	// generate_series produces multiple rows; limit should be respected
	result, err := a.Preview(context.Background(), &runtime.PreviewRequest{
		Node:     sqlNode(t, domain.SQLTransformSpec{SQL: "SELECT unnest(range(100)) AS n"}),
		RowLimit: 5,
	})
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if len(result.Rows) > 5 {
		t.Errorf("expected at most 5 rows, got %d", len(result.Rows))
	}
}

// ── Execute ───────────────────────────────────────────────────────────────────

func TestDuckDBExecuteSelectLiteral(t *testing.T) {
	a := runtime.NewDuckDBAdapter(openTestDuckDB(t))
	result, err := a.Execute(context.Background(), &runtime.ExecutionRequest{
		RunID:  "run-abc",
		Node:   sqlNode(t, domain.SQLTransformSpec{SQL: "SELECT 99 AS val"}),
		Inputs: map[string]string{},
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !result.Success {
		t.Errorf("expected success, error: %v", result.Error)
	}
	if result.ArtifactID == "" {
		t.Error("expected non-empty artifactID")
	}
}

func TestDuckDBExecuteFailsForInvalidSQL(t *testing.T) {
	a := runtime.NewDuckDBAdapter(openTestDuckDB(t))
	result, err := a.Execute(context.Background(), &runtime.ExecutionRequest{
		RunID:  "run-bad",
		Node:   sqlNode(t, domain.SQLTransformSpec{SQL: "SELECT * FROM nonexistent_table_xyz"}),
		Inputs: map[string]string{},
	})
	if err != nil {
		t.Fatalf("unexpected Go error: %v", err)
	}
	if result.Success {
		t.Error("expected failure for SQL referencing a nonexistent table")
	}
}

func TestDuckDBExecuteAndPreviewRejectNonSelectOrStackedSQL(t *testing.T) {
	store := openTestDuckDB(t)
	a := runtime.NewDuckDBAdapter(store)
	ctx := context.Background()
	if err := store.CreateTableAs(ctx, "keep_me", "SELECT 1 AS x"); err != nil {
		t.Fatalf("seed: %v", err)
	}
	for _, sql := range []string{
		"DROP TABLE keep_me",
		"SELECT 1); DROP TABLE keep_me; SELECT (1",
	} {
		node := sqlNode(t, domain.SQLTransformSpec{SQL: sql})
		result, err := a.Execute(ctx, &runtime.ExecutionRequest{RunID: "run-x", Node: node, Inputs: map[string]string{}})
		if err != nil || result.Success {
			t.Errorf("execute %q: expected spec failure, got success=%v err=%v", sql, result != nil && result.Success, err)
		}
		if _, err := a.Preview(ctx, &runtime.PreviewRequest{Node: node, RowLimit: 1}); err == nil {
			t.Errorf("preview %q: expected error", sql)
		}
	}
	if _, err := store.LoadRows(ctx, "keep_me", 0); err != nil {
		t.Fatalf("table was dropped: %v", err)
	}
}
