package transform

import (
	"strings"
	"testing"

	"refinery/src/backend/domain"
)

func TestApplyRefreshesColumnMetadata(t *testing.T) {
	ds := dataset([]domain.Column{
		{Name: "amount", Type: domain.ColumnTypeString},
	}, []domain.Row{
		{"amount": "1,200.50"},
		{"amount": "45"},
		{"amount": ""},
	})

	out, err := Apply(ds, domain.TransformSpec{
		Column: "amount",
		Op:     domain.OpParseNumber,
	})
	if err != nil {
		t.Fatalf("Apply() error = %v", err)
	}

	col := out.Columns[0]
	if col.Type != domain.ColumnTypeFloat {
		t.Fatalf("amount type = %q, want %q", col.Type, domain.ColumnTypeFloat)
	}
	if col.NullCount != 1 {
		t.Fatalf("amount null count = %d, want 1", col.NullCount)
	}
	if got := out.Rows[0]["amount"]; got != 1200.50 {
		t.Fatalf("first amount = %#v, want 1200.50", got)
	}
}

func TestApplyRejectsMissingColumns(t *testing.T) {
	ds := dataset([]domain.Column{
		{Name: "name", Type: domain.ColumnTypeString},
	}, []domain.Row{{"name": "Ada"}})

	_, err := Apply(ds, domain.TransformSpec{
		Column: "email",
		Op:     domain.OpTrim,
	})
	if err == nil {
		t.Fatal("Apply() error = nil, want missing column error")
	}
}

func TestApplyRefusesDuckDBOnlyOperations(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "amount"}}, []domain.Row{{"amount": 2}})
	for _, op := range []domain.TransformOp{
		domain.OpDerived, domain.OpFilterRows, domain.OpSQL, domain.OpJoin, domain.OpUnion, domain.OpApplyCorrections,
		domain.OpSelectColumns, domain.OpRenameColumns, domain.OpCast, domain.OpAggregate, domain.OpAssert,
	} {
		t.Run(string(op), func(t *testing.T) {
			// Reject at dispatch, before checking for any operation parameters.
			if _, err := Apply(ds, domain.TransformSpec{Op: op}); err == nil || !strings.Contains(err.Error(), "only in DuckDB") {
				t.Fatalf("Apply error = %v, want a DuckDB-only error", err)
			}
		})
	}
}

func TestSplitNegativeIndexReturnsNull(t *testing.T) {
	got, err := Cell(domain.OpSplit, "a,b", map[string]interface{}{"index": -1.0})
	if err != nil {
		t.Fatalf("applyOp() error = %v", err)
	}
	if got != nil {
		t.Fatalf("split result = %#v, want nil", got)
	}
}

func dataset(columns []domain.Column, rows []domain.Row) *domain.Dataset {
	return &domain.Dataset{
		ID:       "dataset-1",
		Name:     "test.csv",
		Columns:  columns,
		Rows:     rows,
		RowCount: int64(len(rows)),
	}
}

// parse_date never guesses day/month order, and a set format is the only one
// read. Formats use the same strftime codes as SQL expressions.
func TestParseDateNeverGuessesDayMonthOrder(t *testing.T) {
	for _, c := range []struct {
		value, format string
		want          any
	}{
		{"03/04/2025", "", nil},
		{"13/04/2025", "", nil},
		{"2025-04-03", "", "2025-04-03"},
		{"3 Apr 2025", "", "2025-04-03"},
		{"2025-04-03T10:00:00Z", "", "2025-04-03"},
		{"1700000000", "", nil},
		{"03/04/2025", "%d/%m/%Y", "2025-04-03"},
		{"3/4/2025", "%d/%m/%Y", "2025-04-03"},
		{"03/04/2025", "%m/%d/%Y", "2025-03-04"},
		// A format adds a form; unambiguous dates are still read beside it.
		{"2025-04-03", "%d/%m/%Y", "2025-04-03"},
		{"2025-01-21T08:00:00", "%m/%d/%Y", "2025-01-21"},
		{"13/04/2025", "%m/%d/%Y", nil},
	} {
		got, err := Cell(domain.OpParseDate, c.value, map[string]any{"format": c.format})
		if err != nil || got != c.want {
			t.Errorf("%q with %q: %v (%v), want %v", c.value, c.format, got, err, c.want)
		}
	}
	if got, _ := Cell(domain.OpParseDate, "2025-04-03", map[string]any{"outputFormat": "%d %b %Y"}); got != "03 Apr 2025" {
		t.Errorf("outputFormat: %v", got)
	}
	for _, bad := range []string{"02/01/2006", "%d/%m/%Y at 5", "%Q", "%Y%"} {
		if _, err := Cell(domain.OpParseDate, "2025-04-03", map[string]any{"format": bad}); err == nil {
			t.Errorf("format %q was accepted", bad)
		}
	}
}

// Exact decimal parsing never rounds: a value with more fractional digits
// than the scale is empty, and parse_currency is exact (scale 2) by default.
func TestParseDecimalIsExact(t *testing.T) {
	for _, c := range []struct {
		op     domain.TransformOp
		params map[string]any
		in     string
		want   any
	}{
		{domain.OpParseCurrency, nil, "$1,234.5", "1234.50"},
		{domain.OpParseCurrency, nil, "-$0.00", "0.00"},
		{domain.OpParseCurrency, nil, "$1.255", nil},
		{domain.OpParseCurrency, map[string]any{"scale": 3}, "$1.255", "1.255"},
		{domain.OpParseNumber, map[string]any{"scale": float64(2)}, " +.5 ", "0.50"},
		{domain.OpParseNumber, map[string]any{"scale": float64(0)}, "007", "7"},
		{domain.OpParseNumber, map[string]any{"scale": float64(2)}, "1e3", nil},
		{domain.OpParseNumber, nil, "1.5", 1.5},
	} {
		got, err := Cell(c.op, c.in, c.params)
		if err != nil || got != c.want {
			t.Errorf("%s %v %q = %#v, %v; want %#v", c.op, c.params, c.in, got, err, c.want)
		}
	}
	for _, bad := range []any{-1, 19, 1.5, "2"} {
		if _, err := Cell(domain.OpParseNumber, "1", map[string]any{"scale": bad}); err == nil {
			t.Errorf("scale %v accepted", bad)
		}
	}
}
