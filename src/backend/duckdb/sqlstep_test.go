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

func TestSQLStepHidesAndRejectsSourceOrdinal(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	if err := s.ExecSQL(ctx, `CREATE TABLE ordinal_sql_input AS SELECT 1 AS id, 7 AS "__datamancer_source_ordinal"`); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "ordinal-sql.parquet")
	if err := s.SnapshotParquet(ctx, "ordinal_sql_input", path); err != nil {
		t.Fatal(err)
	}
	input := &domain.Dataset{SnapshotPath: path, Columns: []domain.Column{{Name: "id"}}, Meta: map[string]string{"sourceOrdinal": "true"}}
	query, cleanup, err := s.TransformRelation(ctx, input, domain.TransformSpec{Op: domain.OpSQL, Params: map[string]any{"query": "SELECT * FROM input"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if err := s.CreateViewAs(ctx, "sql_ordinal_result", query); err != nil {
		t.Fatal(err)
	}
	columns, err := s.DescribeTable(ctx, "sql_ordinal_result")
	if err != nil {
		t.Fatal(err)
	}
	for _, column := range columns {
		if column.Name == SourceOrdinalColumn {
			t.Fatal("SQL SELECT * exposed source ordinal")
		}
	}
	if _, _, err := s.TransformRelation(ctx, input, domain.TransformSpec{Op: domain.OpSQL, Params: map[string]any{"query": "SELECT __datamancer_source_ordinal FROM input"}}, nil); err == nil || !strings.Contains(err.Error(), "reserved") {
		t.Fatalf("reserved ordinal reference accepted: %v", err)
	}
}

func TestSQLStepReservedNameOnlyMatchesIdentifiers(t *testing.T) {
	accepted := []string{
		"SELECT '__datamancer_source_ordinal' AS label FROM input",
		"SELECT E'it''s __datamancer_source_ordinal' AS label FROM input",
		"SELECT 1 -- __datamancer_source_ordinal\\nFROM input",
		"SELECT 1 /* __datamancer_source_ordinal */ FROM input",
		"SELECT $$__datamancer_source_ordinal$$ AS label FROM input",
	}
	for _, query := range accepted {
		if _, err := CheckSQLStep(query); err != nil {
			t.Errorf("accepted query rejected: %q: %v", query, err)
		}
	}
	rejected := []string{
		"SELECT __datamancer_source_ordinal FROM input",
		"SELECT \"__datamancer_source_ordinal\" FROM input",
		"SELECT 1 AS __datamancer_source_ordinal FROM input",
		"SELECT * REPLACE (1 AS \"__datamancer_source_ordinal\") FROM input",
	}
	for _, query := range rejected {
		if _, err := CheckSQLStep(query); err == nil || !strings.Contains(err.Error(), "reserved") {
			t.Errorf("reserved identifier accepted: %q: %v", query, err)
		}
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
