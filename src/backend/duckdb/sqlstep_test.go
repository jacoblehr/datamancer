package duckdb

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"datamancer/src/backend/domain"
)

func TestSQLStepRunsInIsolatedSandbox(t *testing.T) {
	s, input := previewFixture(t)
	ctx := t.Context()

	spec := domain.TransformSpec{Op: domain.OpSQL, Params: map[string]any{
		"query": "WITH big AS (SELECT n, label FROM input WHERE n > 1990) SELECT label, n * 2 AS doubled, DATE '2024-01-01' + CAST(n AS INTEGER) AS day FROM big ORDER BY n;"}}
	query, cleanup, err := s.TransformRelation(ctx, input, spec, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CreateViewAs(ctx, "sqlresult", query); err != nil {
		t.Fatal(err)
	}
	got, err := s.LoadRows(ctx, "sqlresult", 0)
	if err != nil {
		t.Fatal(err)
	}
	types, err := s.DescribeTable(ctx, "sqlresult")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Rows) != 10 || fmt.Sprint(got.Rows[0]["doubled"]) != "3982" || types[2].Type != domain.ColumnTypeDate {
		t.Fatalf("sql step result: %v %v", got.Rows[0], types)
	}
	if err := s.DropView(ctx, "sqlresult"); err != nil {
		t.Fatal(err)
	}
	cleanup()
	if entries, _ := filepath.Glob(filepath.Join(s.tempDir, "sqlstep_*")); len(entries) != 0 {
		t.Fatalf("sandbox files left behind: %v", entries)
	}

	secret := filepath.Join(t.TempDir(), "secret.csv")
	if err := os.WriteFile(secret, []byte("a\n1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "leak.csv")
	for name, query := range map[string]string{
		"read file":       "SELECT * FROM read_csv_auto(" + quoteLiteral(secret) + ")",
		"read snapshot":   "SELECT * FROM read_parquet(" + quoteLiteral(input.SnapshotPath) + ")",
		"copy out":        "SELECT 1; COPY input TO " + quoteLiteral(out),
		"attach":          "SELECT * FROM input; ATTACH 'x.db'",
		"not select":      "DROP TABLE input",
		"app tables":      "SELECT * FROM snapshot",
		"load extension":  "SELECT * FROM read_json_auto(" + quoteLiteral(secret) + ")",
		"empty":           "  ",
		"settings change": "SELECT set_config('enable_external_access', 'true')",
	} {
		spec := domain.TransformSpec{Op: domain.OpSQL, Params: map[string]any{"query": query}}
		if q, cleanup, err := s.TransformRelation(ctx, input, spec, nil); err == nil {
			cleanup()
			t.Errorf("%s: query accepted: %s", name, q)
		}
	}
	if _, err := os.Stat(out); err == nil {
		t.Fatal("sandbox wrote a file")
	}
	if _, err := TransformSQL(input.SnapshotPath, input.Columns, spec, input.RowCount); err == nil || !strings.Contains(err.Error(), "sandbox") {
		t.Fatalf("pure compilation must not run sql steps: %v", err)
	}
}

func TestSQLStepPreview(t *testing.T) {
	s, input := previewFixture(t)
	preview, err := s.Preview(t.Context(), input, domain.TransformSpec{Op: domain.OpSQL, Params: map[string]any{"query": "SELECT n FROM input WHERE n <= 100"}}, nil, 5, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Summary.RemovedRows != 1900 || len(preview.After.Rows) != 5 || len(preview.After.Columns) != 1 {
		t.Fatalf("sql preview: %+v", preview.Summary)
	}
}
