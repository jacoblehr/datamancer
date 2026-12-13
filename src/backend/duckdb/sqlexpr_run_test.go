package duckdb

import (
	"fmt"
	"strings"
	"testing"

	"refinery/src/backend/domain"
)

// exprFixture is a small typed table: ints, a float, text with empties, dates.
func exprFixture(t *testing.T) (*Store, string, *domain.Dataset) {
	t.Helper()
	s := openTestStore(t)
	ctx := t.Context()
	ds := snapshotOf(t, s, "items", `SELECT * FROM (VALUES
		(1, 4.0, 'Ada',  DATE '2024-01-31', TRUE),
		(2, 2.5, 'bob',  DATE '2024-02-29', FALSE),
		(3, 10.0, NULL,  DATE '2024-03-15', NULL),
		(NULL, 1.0, 'cy', NULL, TRUE),
		(5, NULL, '',    DATE '2025-12-01', FALSE)) v(qty, price, name, d, flag)`)
	_ = ctx
	return s, ds.SnapshotPath, ds
}

func runExpr(t *testing.T, s *Store, path string, ds *domain.Dataset, spec domain.TransformSpec) (*domain.Dataset, error) {
	t.Helper()
	ctx := t.Context()
	query, err := s.TransformQuery(ctx, path, ds.Columns, spec, ds.RowCount)
	if err != nil {
		return nil, err
	}
	view := fmt.Sprintf("out_%d", len(t.Name()))
	if err := s.CreateViewAs(ctx, view, query); err != nil {
		return nil, err
	}
	return s.LoadRows(ctx, view, 0)
}

func derived(expr string) domain.TransformSpec {
	return domain.TransformSpec{Op: domain.OpDerived, OutputColumn: "out", Params: map[string]any{"lang": "sql", "expression": expr}}
}

func filter(expr, mode string) domain.TransformSpec {
	params := map[string]any{"lang": "sql", "expression": expr}
	if mode != "" {
		params["mode"] = mode
	}
	return domain.TransformSpec{Op: domain.OpFilterRows, Params: params}
}

func column(t *testing.T, out *domain.Dataset, name string) []string {
	t.Helper()
	var values []string
	for _, row := range out.Rows {
		values = append(values, fmt.Sprint(row[name]))
	}
	return values
}

func TestDerivedSQLExpressionsAreTypedAndNullPropagate(t *testing.T) {
	s, path, ds := exprFixture(t)
	cases := []struct {
		expr string
		want []string
	}{
		{"qty * price", []string{"4", "5", "30", "<nil>", "<nil>"}}, // null in, null out
		{"qty // 2", []string{"0", "1", "1", "<nil>", "2"}},         // integer division
		{"round(price * 1.1, 1)", []string{"4.4", "2.8", "11", "1.1", "<nil>"}},
		{"CASE WHEN qty > 2 THEN 'big' WHEN qty > 0 THEN 'small' ELSE 'none' END", []string{"small", "small", "big", "none", "big"}},
		{"coalesce(name, 'unknown')", []string{"Ada", "bob", "unknown", "cy", ""}},
		{"upper(left(name, 1)) || lower(substr(name, 2))", []string{"Ada", "Bob", "<nil>", "Cy", ""}},
		// SQL's three-valued logic: "false OR NULL" is NULL, not false (row 3).
		{"qty > 1 AND price < 5 OR flag", []string{"true", "true", "<nil>", "true", "<nil>"}},
		{"year(d)", []string{"2024", "2024", "2024", "<nil>", "2025"}},
		{"strftime(d, '%Y-%m')", []string{"2024-01", "2024-02", "2024-03", "<nil>", "2025-12"}},
	}
	for _, c := range cases {
		out, err := runExpr(t, s, path, ds, derived(c.expr))
		if err != nil {
			t.Errorf("%s: %v", c.expr, err)
			continue
		}
		got := column(t, out, "out")
		if strings.Join(got, ",") != strings.Join(c.want, ",") {
			t.Errorf("%s:\n  got  %v\n  want %v", c.expr, got, c.want)
		}
	}
}

func TestDerivedSQLCanReplaceAColumnInPlace(t *testing.T) {
	s, path, ds := exprFixture(t)
	spec := derived("coalesce(price, 0) * 2")
	spec.OutputColumn = "price"
	out, err := runExpr(t, s, path, ds, spec)
	if err != nil {
		t.Fatal(err)
	}
	if got := column(t, out, "price"); strings.Join(got, ",") != "8,5,20,2,0" || len(out.Columns) != len(ds.Columns) {
		t.Errorf("price = %v, %d columns", got, len(out.Columns))
	}
}

func TestFilterSQLTreatsEmptyAsNotTrue(t *testing.T) {
	s, path, ds := exprFixture(t)
	names := func(spec domain.TransformSpec) string {
		out, err := runExpr(t, s, path, ds, spec)
		if err != nil {
			t.Fatalf("%v: %v", spec.Params, err)
		}
		return strings.Join(column(t, out, "name"), ",")
	}
	// qty > 1 is NULL for the row with no qty: not true, so keep drops it ...
	if got := names(filter("qty > 1", "")); got != "bob,<nil>," {
		t.Errorf("keep: %s", got)
	}
	// ... and remove keeps it, rather than SQL's NOT NULL dropping it too.
	if got := names(filter("qty > 1", "remove")); got != "Ada,cy" {
		t.Errorf("remove: %s", got)
	}
	if got := names(filter("name IS NOT NULL AND name <> '' AND (qty < 3 OR price > 5)", "")); got != "Ada,bob" {
		t.Errorf("and/or: %s", got)
	}
	if got := names(filter("name IN ('Ada', 'cy')", "")); got != "Ada,cy" {
		t.Errorf("in: %s", got)
	}
	if got := names(filter("flag", "")); got != "Ada,cy" {
		t.Errorf("a boolean column: %s", got)
	}
}

func TestSQLExpressionErrorsAreReportedBeforeAnyRowIsRead(t *testing.T) {
	s, path, ds := exprFixture(t)
	for _, c := range []struct {
		spec domain.TransformSpec
		want string
	}{
		{derived("random()"), `"random" is not allowed`},
		{derived("(SELECT 1)"), "subqueries"},
		{filter("1 FROM items --", ""), "invalid expression"}, // refused as a syntax error, before any shape check is needed
		{derived("qty * prise"), "Candidate bindings"},        // DuckDB's own suggestion, at run time
		{func() domain.TransformSpec {
			spec := derived("qty")
			spec.Params["lang"] = "python"
			return spec
		}(), "not supported"},
	} {
		if _, err := runExpr(t, s, path, ds, c.spec); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: error %v, want one containing %q", c.spec.Params, err, c.want)
		}
	}
}

// The classic language was removed. A step without lang: sql must fail with a
// message about that, including when its expression happens to be valid SQL:
// lower(trim(name)) is valid SQL, but an empty value stays NULL there while the
// classic language turned it into "", so reading it as SQL would change results
// silently.
func TestStepsWithoutLangFailInsteadOfBeingReadAsSQL(t *testing.T) {
	s, path, ds := exprFixture(t)
	for _, c := range []struct {
		name string
		spec domain.TransformSpec
	}{
		{"derived, valid as SQL", domain.TransformSpec{Op: domain.OpDerived, OutputColumn: "out", Params: map[string]any{"expression": "lower(trim(name))"}}},
		{"derived, classic syntax", domain.TransformSpec{Op: domain.OpDerived, OutputColumn: "out", Params: map[string]any{"expression": `if(name == "bob", "B", "other")`}}},
		{"filter, valid as SQL", domain.TransformSpec{Op: domain.OpFilterRows, Params: map[string]any{"expression": "qty > 1"}}},
		{"filter, classic syntax", domain.TransformSpec{Op: domain.OpFilterRows, Params: map[string]any{"expression": `name == "bob"`}}},
		{"empty lang", domain.TransformSpec{Op: domain.OpFilterRows, Params: map[string]any{"lang": "", "expression": "qty > 1"}}},
	} {
		_, err := runExpr(t, s, path, ds, c.spec)
		if err == nil || !strings.Contains(err.Error(), "classic expression language was removed") {
			t.Errorf("%s: error %v, want the removal message", c.name, err)
		}
	}
}
