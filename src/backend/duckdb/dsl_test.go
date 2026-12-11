package duckdb

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"refinery/src/backend/domain"
	"refinery/src/backend/transform"
)

// dslValues stress fmt.Sprint/Sscanf semantics: prefixes, spaces, newlines,
// overflow, NaN/Inf spellings, underscores, Unicode spaces and case, and the
// "<nil>" text Go uses for nil.
var dslValues = []any{
	"", nil, "  5", "12abc", "1e400", "-1e400", "1e-400", "nan", "NaN", "inf", "-Inf", "+inf5",
	"infinity", "1P5", "1p_5", "1p", "1_000", "0.5", ".5", "5.", "-", "+", ".", "e5", "1e", "1e5",
	"1E+2x", "abc", "true", "false", "no", "0", " no ", "\n5", "\r\n5", "\u00a05", "\u20035", "<nil>",
	"ä", "ß", "straße", "user@Example.com", "a@b@c", "x@", "foo bar\tbaz  qux", "  \t ", "3", "10",
	"9", "-0", "Paris", "pear", "1.5.3", "--5", "nana", "in5", "1__0", "_1", "1_", "1_.5", "1._5",
	"1.0_1", "1e1_0", "1_0e2", "0_7", "1e+", "1e-5", "+.5", "-.5e-3", "Inf", "INFINITY", " -inf",
	"\t+5", "5\n", "nan5", "123456789012345678901234567890", "0.1e1", "5e-324", "1.7976931348623157e308",
	"1.8e308", "-1.8e308", "4.9e-325", "00012", "1e0000000000000000000005", "٣", "５",
}

func dslFixture(t *testing.T) (*Store, string, *domain.Dataset) {
	t.Helper()
	s := openTestStore(t)
	ctx := t.Context()
	if err := s.ExecSQL(ctx, `CREATE TABLE input (a VARCHAR, b VARCHAR, n BIGINT, d DATE)`); err != nil {
		t.Fatal(err)
	}
	for i, a := range dslValues {
		b := dslValues[(i*7+3)%len(dslValues)]
		var day any
		if i%5 != 0 {
			day = fmt.Sprintf("2024-%02d-%02d", i%12+1, i%28+1)
		}
		if _, err := s.DB().ExecContext(ctx, "INSERT INTO input VALUES (?, ?, ?, ?::DATE)", a, b, i*37-900, day); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "dsl.parquet")
	if err := s.SnapshotParquet(ctx, "input", path); err != nil {
		t.Fatal(err)
	}
	ds, err := s.LoadRows(ctx, "input", 0)
	if err != nil {
		t.Fatal(err)
	}
	if ds.Columns, err = s.DescribeTable(ctx, "input"); err != nil {
		t.Fatal(err)
	}
	return s, path, ds
}

func TestDSLAgreesWithGo(t *testing.T) {
	s, path, ds := dslFixture(t)
	ctx := t.Context()
	expressions := []string{
		`a`, `trim(a)`, `lower(a)`, `upper(a)`, `normalize_whitespace(a)`, `replace(a, "a", "X")`,
		`replace(a, "e", b)`, `extract_domain(a)`, `coalesce(a, b)`, `coalesce(a, "dflt")`,
		`coalesce(null, a)`, `coalesce(null)`, `is_blank(a)`, `is_valid_email(a)`, `contains(a, b)`,
		`contains(a, "5")`, `contains(a, null)`, `starts_with(a, b)`, `ends_with(a, "c")`,
		`regex_extract(a, "[0-9]+")`, `regex_extract(a, "x*")`, `regex_extract(a, "[a-z]+", 1)`,
		`if(a, "T", "F")`, `if(a == b, a, b)`, `if(is_blank(a), null, a)`, `if(contains(a, "@"), true, false)`,
		`a == b`, `a != "5"`, `a == null`, `a == true`, `a == 5`, `a == 0.5`, `a < b`, `a <= 5`, `a > 5`,
		`a >= b`, `5 < a`, `a > -1`, `a < 0.5`, `-0 == a`, `lower(trim(a)) == "no"`, `true`, `false`,
		`null`, `"lit"`, `5`, `0`, `upper(extract_domain(a))`, `trim(coalesce(a, b)) > 2`,
	}
	for _, expression := range expressions {
		specs := []domain.TransformSpec{
			{Op: domain.OpDerived, OutputColumn: "out", Params: map[string]any{"expression": expression}},
			{Op: domain.OpDerived, OutputColumn: "a", Params: map[string]any{"expression": expression}},
			{Op: domain.OpFilterRows, Params: map[string]any{"expression": expression}},
			{Op: domain.OpFilterRows, Params: map[string]any{"expression": expression, "mode": "remove"}},
		}
		for _, spec := range specs {
			t.Run(fmt.Sprintf("%s/%s/%v", spec.Op, spec.OutputColumn, spec.Params), func(t *testing.T) {
				query, err := TransformSQL(path, ds.Columns, spec, ds.RowCount)
				if err != nil {
					t.Fatalf("compile: %v", err)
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
				if len(got.Rows) != len(want.Rows) {
					t.Fatalf("SQL kept %d rows, Go %d\n SQL %s\n Go %s", len(got.Rows), len(want.Rows), jsonText(got.Rows), jsonText(want.Rows))
				}
				for i := range got.Rows {
					if jsonText(got.Rows[i]) != jsonText(want.Rows[i]) {
						t.Errorf("row %d: SQL %s, Go %s", i, jsonText(got.Rows[i]), jsonText(want.Rows[i]))
					}
				}
			})
		}
	}
}

// Derived steps whose expression has no SQL compilation use the Go path.
// Filters use the filter UDF instead (TestDSLFilterUDFAgreesWithGo).
var uncompilableExpressions = []string{
	`split(a, ",")`, `parse_number(a)`, `parse_date(a)`, `map(a, b)`, `if(a, 1, "x")`, `if(a, 1, 2)`,
	`coalesce(a, true)`, `replace(a, "", "x")`, `regex_extract(a, b)`, `regex_extract(a, "(")`,
	`unknown(a)`, `n == 1`, `n > 100`, `d == "2024-02-03"`, `if(a, b)`, `contains(parse_date(a), "2024")`,
	`trim(d)`, `parse_number(b) > 1`,
}

func TestDSLUnsupportedUsesGoPath(t *testing.T) {
	_, path, ds := dslFixture(t)
	for _, expression := range uncompilableExpressions {
		spec := domain.TransformSpec{Op: domain.OpDerived, OutputColumn: "out", Params: map[string]any{"expression": expression}}
		if _, err := TransformSQL(path, ds.Columns, spec, ds.RowCount); !errors.Is(err, ErrUnsupportedTransform) {
			t.Errorf("derived %q: err = %v, want ErrUnsupportedTransform", expression, err)
		}
	}
	for _, op := range []domain.TransformOp{domain.OpDerived, domain.OpFilterRows} {
		spec := domain.TransformSpec{Op: op, OutputColumn: "out", Params: map[string]any{"expression": "trim("}}
		if _, err := TransformSQL(path, ds.Columns, spec, ds.RowCount); !errors.Is(err, ErrUnsupportedTransform) {
			t.Errorf("%s parse error should let Go report it: %v", op, err)
		}
	}
}

func TestDSLFilterUDFAgreesWithGo(t *testing.T) {
	s, path, ds := dslFixture(t)
	for _, expression := range uncompilableExpressions {
		for _, mode := range []string{"keep", "remove"} {
			spec := domain.TransformSpec{Op: domain.OpFilterRows, Params: map[string]any{"expression": expression, "mode": mode}}
			t.Run(expression+"/"+mode, func(t *testing.T) {
				query, err := TransformSQL(path, ds.Columns, spec, ds.RowCount)
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(query, filterUDF) {
					t.Fatalf("expected the filter UDF: %s", query)
				}
				assertSQLMatchesGo(t, s, path, ds, spec)
			})
		}
	}
}

func TestDSLExoticNumbersRaiseGoFallback(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	for _, value := range []string{"1p5", " 1.5p-1x", "0x10", "-0X1p4", ".5p2", "1_0p2"} {
		if err := s.ExecSQL(ctx, "CREATE OR REPLACE TABLE input AS SELECT "+quoteLiteral(value)+" AS a"); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "exotic.parquet")
		if err := s.SnapshotParquet(ctx, "input", path); err != nil {
			t.Fatal(err)
		}
		columns := []domain.Column{{Name: "a", Type: domain.ColumnTypeString}}
		query, err := TransformSQL(path, columns, domain.TransformSpec{Op: domain.OpFilterRows, Params: map[string]any{"expression": "a > 1"}}, 1)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.CreateViewAs(ctx, "result", query); err != nil {
			t.Fatal(err)
		}
		if _, err := s.LoadRows(ctx, "result", 0); !IsGoFallback(err) {
			t.Errorf("%q: err = %v, want Go fallback marker", value, err)
		}
	}
}
