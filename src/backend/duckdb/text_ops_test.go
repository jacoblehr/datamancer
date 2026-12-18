package duckdb

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/reference"
)

// textOpValues stress word splitting, Unicode spaces and case, separators,
// regex edge cases and empty/null input.
var textOpValues = []any{
	nil, "", "  ", "hello world", "  hELLO   wORLD\t\tagain ", "straße ßtraße", "ǆemal ǅ", "élan ÉCOLE",
	"a,b,,c", " a , b ", "a,b", ",", "x", "über,Ärger,ß", "\u00a0nbsp\u2003word\u2028line", "o'neil mcdonald-smith",
	"abc123def456", "no digits", "user@example.com", "2024-01-02", "a\nb", "ﬁne ﬂow", "İstanbul ılık", "123",
}

func textOpsFixture(t *testing.T, values []any) (*Store, string, *domain.Dataset) {
	t.Helper()
	s := openTestStore(t)
	ctx := t.Context()
	if err := s.ExecSQL(ctx, `CREATE TABLE input (v VARCHAR, n BIGINT)`); err != nil {
		t.Fatal(err)
	}
	for i, v := range values {
		if _, err := s.DB().ExecContext(ctx, "INSERT INTO input VALUES (?, ?)", v, i*1111-5000); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "text.parquet")
	if err := s.SnapshotParquet(ctx, "input", path); err != nil {
		t.Fatal(err)
	}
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
	return s, path, ds
}

func assertSQLMatchesGo(t *testing.T, s *Store, path string, ds *domain.Dataset, spec domain.TransformSpec) {
	t.Helper()
	query, err := TransformSQL(path, ds.Columns, spec, ds.RowCount)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if err := s.CreateViewAs(t.Context(), "result", query); err != nil {
		t.Fatal(err)
	}
	got, err := s.LoadRows(t.Context(), "result", 0)
	if err != nil {
		t.Fatal(err)
	}
	want, err := reference.Apply(ds, spec)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Rows) != len(want.Rows) {
		t.Fatalf("SQL %d rows, Go %d", len(got.Rows), len(want.Rows))
	}
	for i := range got.Rows {
		if jsonText(got.Rows[i]) != jsonText(want.Rows[i]) {
			t.Errorf("row %d: SQL %s, Go %s", i, jsonText(got.Rows[i]), jsonText(want.Rows[i]))
		}
	}
}

func TestTextOpsAgreeWithGo(t *testing.T) {
	s, path, ds := textOpsFixture(t, textOpValues)
	specs := []domain.TransformSpec{
		{Column: "v", Op: domain.OpTitleCase},
		{Column: "n", Op: domain.OpTitleCase},
		{Column: "v", Op: domain.OpSplit},
		{Column: "v", Op: domain.OpSplit, Params: map[string]any{"sep": ",", "index": "1"}},
		{Column: "v", Op: domain.OpSplit, Params: map[string]any{"sep": " ", "index": float64(2)}},
		{Column: "v", Op: domain.OpSplit, Params: map[string]any{"sep": "ß", "index": 1}},
		{Column: "v", Op: domain.OpSplit, Params: map[string]any{"index": -1}},
		{Column: "v", Op: domain.OpSplit, Params: map[string]any{"index": "x"}, OutputColumn: "part"},
		{Column: "v", Op: domain.OpExtractRegex, Params: map[string]any{"pattern": `\d+`}},
		{Column: "v", Op: domain.OpExtractRegex, Params: map[string]any{"pattern": `x*`}},
		{Column: "v", Op: domain.OpExtractRegex, Params: map[string]any{"pattern": `(?i)É\w+`}},
		{Column: "v", Op: domain.OpExtractRegex, Params: map[string]any{"pattern": `^\p{Lu}\S*`}},
		{Column: "v", Op: domain.OpExtractRegex, Params: map[string]any{"pattern": ""}},
		{Column: "n", Op: domain.OpExtractRegex, Params: map[string]any{"pattern": `-?\d{2}`}},
		{Column: "v", Op: domain.OpValidateRegex, Params: map[string]any{"pattern": `^[a-z ]+$`}},
		{Column: "v", Op: domain.OpValidateRegex, Params: map[string]any{"pattern": `b$`}},
		{Column: "v", Op: domain.OpValidateRegex, Params: map[string]any{"pattern": ""}},
		{Columns: []string{"v", "n"}, Op: domain.OpValidateRegex, Params: map[string]any{"pattern": `\d`}},
	}
	for _, spec := range specs {
		t.Run(fmt.Sprintf("%s/%s/%v", spec.Op, spec.Column, spec.Params), func(t *testing.T) {
			assertSQLMatchesGo(t, s, path, ds, spec)
		})
	}
	invalid := domain.TransformSpec{Column: "v", Op: domain.OpExtractRegex, Params: map[string]any{"pattern": "("}}
	if _, err := TransformSQL(path, ds.Columns, invalid, ds.RowCount); err == nil || !strings.Contains(err.Error(), "invalid regex") {
		t.Fatalf("invalid pattern should be reported: %v", err)
	}
}

var parseValues = []any{
	nil, "", "12", " 12.50 ", "1,234.5", "1, 234", "-0", "+.5", "5.", ".", "-", "1e3", "1E-2", "1e400", "-1e400",
	"1e-400", "5e-324", "0x10", "0x1p4", "inf", "NaN", "1_000", "12abc", "\u00a012\u2003", "$1,234.56", "€ 9,99",
	"£-3", "¥1e2", "$$5", "USD 5", "5$", "1.7976931348623157e308", "00012",
	"http://example.com", "HTTPS://Example.com:8080/a/b?q=1#frag", "https://user:pw@host/path", "http://[::1]:80/",
	"ftp://example.com", "http://", "http:///path", "http://exa mple.com", "http://host/a b", "https://host/\u00a0x",
	"http://host:123456", "http://@host", "http://host?x", "http://ho#st", "https://例え.jp/パス", "//example.com",
	"http://host/\x7f", "https://host:/x",
}

func TestParseAndURLOpsAgreeWithGo(t *testing.T) {
	s, path, ds := textOpsFixture(t, parseValues)
	for _, spec := range []domain.TransformSpec{
		{Column: "v", Op: domain.OpParseNumber},
		{Column: "v", Op: domain.OpParseCurrency},
		{Column: "v", Op: domain.OpValidateURL},
		{Column: "n", Op: domain.OpParseNumber, OutputColumn: "num"},
		{Column: "n", Op: domain.OpParseCurrency},
		{Column: "v", Op: domain.OpParseNumber, Params: map[string]any{"scale": float64(0)}},
		{Column: "v", Op: domain.OpParseNumber, Params: map[string]any{"scale": float64(3)}},
		{Column: "v", Op: domain.OpParseCurrency, Params: map[string]any{"scale": 0}},
		{Column: "n", Op: domain.OpParseNumber, Params: map[string]any{"scale": float64(4)}},
	} {
		t.Run(fmt.Sprintf("%s/%s", spec.Op, spec.Column), func(t *testing.T) {
			assertSQLMatchesGo(t, s, path, ds, spec)
		})
	}
}
