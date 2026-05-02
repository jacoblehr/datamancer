package transform

import (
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

func TestPreviewCountsDerivedColumnAsChanged(t *testing.T) {
	ds := dataset([]domain.Column{
		{Name: "first", Type: domain.ColumnTypeString},
		{Name: "last", Type: domain.ColumnTypeString},
	}, []domain.Row{
		{"first": "Ada", "last": "Lovelace"},
		{"first": "Grace", "last": "Hopper"},
	})

	diff, err := Preview(ds, domain.TransformSpec{
		Op:           domain.OpDerived,
		OutputColumn: "full_name",
		Params: map[string]interface{}{
			"expression": "first",
		},
	}, 100)
	if err != nil {
		t.Fatalf("Preview() error = %v", err)
	}

	if diff.Summary.ChangedRows != 2 {
		t.Fatalf("changed rows = %d, want 2", diff.Summary.ChangedRows)
	}
	if got := diff.After.Rows[0]["full_name"]; got != "Ada" {
		t.Fatalf("derived value = %#v, want Ada", got)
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

func TestSplitNegativeIndexReturnsNull(t *testing.T) {
	got, err := applyOp(domain.OpSplit, "a,b", map[string]interface{}{"index": -1.0}, nil)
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
