package duckdb

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"refinery/src/backend/domain"
	"refinery/src/backend/transform"
)

func TestSnapshotTransformsAgreeWithGo(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	if err := s.ExecSQL(ctx, `CREATE TABLE input (name VARCHAR, email VARCHAR, flag VARCHAR, grp VARCHAR)`); err != nil {
		t.Fatal(err)
	}
	values := [][]any{
		{"\u00a0 Alice \t", "ALICE@example.com", " yes ", "a|b"},
		{nil, "invalid", "no", "a|b"},
		{"Bob", nil, "unknown", "a"},
		{"Carol", "carol@example.com", "true", "a"},
	}
	for _, row := range values {
		if _, err := s.DB().ExecContext(ctx, "INSERT INTO input VALUES (?, ?, ?, ?)", row...); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "source's snapshot.parquet")
	if err := s.SnapshotParquet(ctx, "input", path); err != nil {
		t.Fatal(err)
	}
	ds, err := s.LoadRows(ctx, "input", 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, spec := range []domain.TransformSpec{
		{Column: "name", Op: domain.OpTrim},
		{Column: "email", Op: domain.OpLowerCase},
		{Column: "email", Op: domain.OpUpperCase, OutputColumn: "upper_email"},
		{Column: "name", Op: domain.OpReplace, Params: map[string]any{"from": "o", "to": "' quote"}},
		{Column: "name", Op: domain.OpFill, Params: map[string]any{"value": "missing"}},
		{Column: "grp", Op: domain.OpMapEnum, Params: map[string]any{"mapping": map[string]any{"a": "renamed", "a|b": nil}}},
		{Column: "email", Op: domain.OpValidateEmail},
		{Column: "email", Op: domain.OpExtractDomain},
		{Column: "flag", Op: domain.OpParseBoolean},
		{Op: domain.OpSliceRows, Params: map[string]any{"start": float64(1), "count": float64(2)}},
		{Op: domain.OpSliceRows, Params: map[string]any{"start": float64(500), "end": float64(0)}},
		{Op: domain.OpDedupRows, Params: map[string]any{"columns": []any{"grp"}}},
		{Op: domain.OpDedupRows, Params: map[string]any{"columns": []any{"grp"}, "keep": "last"}},
	} {
		t.Run(string(spec.Op)+"/"+spec.OutputColumn+"/"+jsonText(spec.Params), func(t *testing.T) {
			query, err := TransformSQL(path, ds.Columns, spec, ds.RowCount)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.CreateViewAs(ctx, "result", query); err != nil {
				t.Fatal(err)
			}
			got, err := s.LoadRows(ctx, "result", 0)
			if err != nil {
				t.Fatal(err)
			}
			want, err := transform.Apply(ds, spec)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Rows) != len(want.Rows) || (len(got.Rows) > 0 && jsonText(got.Rows) != jsonText(want.Rows)) {
				t.Fatalf("SQL rows %s != Go rows %s", jsonText(got.Rows), jsonText(want.Rows))
			}
		})
	}
	nonASCII, err := s.HasNonASCII(ctx, path, []string{"name"})
	if err != nil || !nonASCII {
		t.Fatalf("Unicode case guard: %t, %v", nonASCII, err)
	}
	if _, err := TransformSQL(path, ds.Columns, domain.TransformSpec{Column: "name", Op: domain.OpParseDate}, ds.RowCount); !errors.Is(err, ErrUnsupportedTransform) {
		t.Fatalf("unsupported: %v", err)
	}
}

func jsonText(value any) string { data, _ := json.Marshal(value); return string(data) }

func TestEngineLimitsCancellationAndSpillCleanup(t *testing.T) {
	s, err := Open("")
	if err != nil {
		t.Fatal(err)
	}
	dir := s.tempDir
	var threads int
	if err := s.DB().QueryRow("SELECT current_setting('threads')").Scan(&threads); err != nil || threads != 2 {
		t.Fatalf("threads %d: %v", threads, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := s.ExecSQL(ctx, "SELECT 1"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled query: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("spill directory not removed: %v", err)
	}
}
