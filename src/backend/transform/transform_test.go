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

// Expressions run only in DuckDB; the in-memory engine must refuse them rather
// than guess a language.
func TestApplyRefusesExpressionSteps(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "amount"}}, []domain.Row{{"amount": 2}})
	for _, spec := range []domain.TransformSpec{
		{Op: domain.OpDerived, OutputColumn: "o", Params: map[string]any{"lang": "sql", "expression": "amount * 2"}},
		{Op: domain.OpFilterRows, Params: map[string]any{"lang": "sql", "expression": "amount > 1"}},
	} {
		if _, err := Apply(ds, spec); err == nil || !strings.Contains(err.Error(), "only in DuckDB") {
			t.Errorf("%s: %v", spec.Op, err)
		}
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
