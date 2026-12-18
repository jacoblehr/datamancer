package duckdb

import (
	"fmt"
	"path/filepath"
	"testing"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/reference"
)

// Cell operations on integer and boolean columns use the SQL path; Go applies
// them to fmt.Sprint text, which equals DuckDB's VARCHAR cast for these types.
func TestTypedCellTransformsAgreeWithGo(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	if err := s.ExecSQL(ctx, `CREATE TABLE input AS SELECT * FROM (VALUES
		(0::BIGINT, -7::INTEGER, 170141183460469231731687303715884105727::HUGEINT, 18446744073709551615::UBIGINT, true),
		(1, 0, -170141183460469231731687303715884105727, 0, false),
		(NULL, NULL, NULL, NULL, NULL),
		(-9223372036854775808, 2147483647, 0, 42, true)
	) v(i, small, huge, u, flag)`); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "typed.parquet")
	if err := s.SnapshotParquet(ctx, "input", path); err != nil {
		t.Fatal(err)
	}
	// Load the Go baseline from the snapshot, as the server does: Parquet has
	// no 128-bit integer, so DuckDB stores HUGEINT snapshot columns as DOUBLE.
	if err := s.OpenParquetView(ctx, path, "snapshot"); err != nil {
		t.Fatal(err)
	}
	ds, err := s.LoadRows(ctx, "snapshot", 0)
	if err != nil {
		t.Fatal(err)
	}
	if ds.Columns, err = s.DescribeTable(ctx, "snapshot"); err != nil {
		t.Fatal(err)
	}
	for _, column := range []string{"i", "small", "u", "flag"} {
		for _, spec := range []domain.TransformSpec{
			{Column: column, Op: domain.OpTrim},
			{Column: column, Op: domain.OpUpperCase},
			{Column: column, Op: domain.OpReplace, Params: map[string]any{"from": "1", "to": "one"}},
			{Column: column, Op: domain.OpFill, Params: map[string]any{"value": "missing"}},
			{Column: column, Op: domain.OpMapEnum, Params: map[string]any{"mapping": map[string]any{"0": "zero", "true": "yes"}}},
			{Column: column, Op: domain.OpParseBoolean, OutputColumn: "parsed"},
			{Column: column, Op: domain.OpExtractDomain, OutputColumn: "domain"},
		} {
			t.Run(fmt.Sprintf("%s/%s", column, spec.Op), func(t *testing.T) {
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
				want, err := reference.Apply(ds, spec)
				if err != nil {
					t.Fatal(err)
				}
				if jsonText(got.Rows) != jsonText(want.Rows) {
					t.Fatalf("SQL %s\n Go %s", jsonText(got.Rows), jsonText(want.Rows))
				}
			})
		}
	}
}

// Text steps keep nulls null (only fill_null fills them), and steps that cannot
// change an integer or boolean keep the column's type.
func TestCellStepsKeepNullsAndTypes(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	if err := s.ExecSQL(ctx, `CREATE TABLE nulls AS SELECT * FROM (VALUES (' a ', 5::BIGINT, true), (NULL, NULL, NULL)) v(name, qty, flag)`); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "nulls.parquet")
	if err := s.SnapshotParquet(ctx, "nulls", path); err != nil {
		t.Fatal(err)
	}
	columns, err := s.DescribeTable(ctx, "nulls")
	if err != nil {
		t.Fatal(err)
	}
	check := func(spec domain.TransformSpec, column, want string) {
		t.Helper()
		query, err := TransformSQL(path, columns, spec, 2)
		if err != nil {
			t.Fatal(err)
		}
		var got string
		if err := s.DB().QueryRowContext(ctx, "SELECT typeof("+quoteIdent(column)+") || ':' || coalesce(CAST("+quoteIdent(column)+" AS VARCHAR), 'NULL') || '/' || coalesce(CAST(lead("+quoteIdent(column)+") OVER () AS VARCHAR), 'NULL') FROM ("+query+") LIMIT 1").Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s %s: got %s, want %s", spec.Op, column, got, want)
		}
	}
	check(domain.TransformSpec{Column: "name", Op: domain.OpTrim}, "name", "VARCHAR:a/NULL")
	check(domain.TransformSpec{Column: "name", Op: domain.OpReplace, Params: map[string]any{"from": "a", "to": "b"}}, "name", "VARCHAR: b /NULL")
	check(domain.TransformSpec{Column: "name", Op: domain.OpReplace, Params: map[string]any{"from": "a", "to": "b", "mode": "exact"}}, "name", "VARCHAR: a /NULL")
	check(domain.TransformSpec{Column: "name", Op: domain.OpReplace, Params: map[string]any{"from": " a ", "to": "B's", "mode": "exact"}}, "name", "VARCHAR:B's/NULL")
	check(domain.TransformSpec{Column: "name", Op: domain.OpFill, Params: map[string]any{"value": "?"}}, "name", "VARCHAR: a /?")
	check(domain.TransformSpec{Column: "qty", Op: domain.OpTrim}, "qty", "BIGINT:5/NULL")
	check(domain.TransformSpec{Column: "flag", Op: domain.OpLowerCase}, "flag", "BOOLEAN:true/NULL")
}
