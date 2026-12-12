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

func TestApplyDerivedUsesEachRowWithoutChangingInput(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "amount"}}, []domain.Row{{"amount": 2}, {"amount": 5}})
	spec := domain.TransformSpec{Op: domain.OpDerived, OutputColumn: "overLimit", Params: map[string]any{"expression": "amount > 3"}}
	out, err := Apply(ds, spec)
	if err != nil {
		t.Fatal(err)
	}
	if out.SourceID != ds.ID || out.RowCount != 2 || out.Rows[0]["overLimit"] != false || out.Rows[1]["overLimit"] != true {
		t.Fatalf("unexpected derived result: %+v", out)
	}
	if _, exists := ds.Rows[0]["overLimit"]; exists {
		t.Fatal("derived expression changed the source row")
	}

	spec.Params["expression"] = "amount * "
	if _, err := Apply(ds, spec); err == nil || !strings.Contains(err.Error(), "row 0: invalid expression") {
		t.Fatalf("expected contextual parse error, got %v", err)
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
