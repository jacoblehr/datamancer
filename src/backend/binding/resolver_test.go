package binding

import (
	"reflect"
	"testing"

	"refinery/src/backend/domain"
)

func TestReviewAndApplyCanonicalNames(t *testing.T) {
	contract := domain.InputContract{ID: "main", Schema: []domain.ColumnContract{
		{Name: "name", Type: domain.ColumnTypeString, Required: true},
		{Name: "note", Type: domain.ColumnTypeString},
	}}
	actual := &domain.Dataset{ID: "input", Columns: []domain.Column{{Name: "Customer", Type: domain.ColumnTypeString}, {Name: "extra", Type: domain.ColumnTypeString}},
		Rows: []domain.Row{{"Customer": "Alice", "extra": "keep"}}, RowCount: 1}
	approved := Review(contract, actual, []domain.ColumnMapping{{ExpectedName: "name", ActualName: "Customer"}})
	if approved.Status != domain.BindingStatusReady || approved.DatasetID != actual.ID {
		t.Fatalf("review: %+v", approved)
	}
	got, err := Apply(contract, actual, approved)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Rows, []domain.Row{{"name": "Alice", "extra": "keep", "note": nil}}) {
		t.Fatalf("canonical rows: %+v", got.Rows)
	}
	got.Rows[0]["name"] = "changed"
	if actual.Rows[0]["Customer"] != "Alice" || actual.Columns[0].Name != "Customer" {
		t.Fatal("binding mutated its captured input")
	}
}

func TestReviewRejectsUnsafeOrForgedMappings(t *testing.T) {
	contract := domain.InputContract{ID: "main", Schema: []domain.ColumnContract{
		{Name: "name", Type: domain.ColumnTypeString, Required: true},
		{Name: "amount", Type: domain.ColumnTypeFloat, Required: true},
	}}
	actual := &domain.Dataset{ID: "input", Columns: []domain.Column{
		{Name: "customer", Type: domain.ColumnTypeString}, {Name: "price", Type: domain.ColumnTypeFloat}, {Name: "unrelated", Type: domain.ColumnTypeString},
	}}
	for name, mappings := range map[string][]domain.ColumnMapping{
		"missing required":   {{ExpectedName: "name", ActualName: "customer"}},
		"unknown actual":     {{ExpectedName: "name", ActualName: "missing"}, {ExpectedName: "amount", ActualName: "price"}},
		"unknown expected":   {{ExpectedName: "fake", ActualName: "customer"}},
		"duplicate expected": {{ExpectedName: "name", ActualName: "customer"}, {ExpectedName: "name", ActualName: "unrelated"}},
		"reused source":      {{ExpectedName: "name", ActualName: "customer"}, {ExpectedName: "amount", ActualName: "customer"}},
		"forged type flags":  {{ExpectedName: "name", ActualName: "customer"}, {ExpectedName: "amount", ActualName: "unrelated", TypeMismatch: false, Confidence: 1}},
	} {
		t.Run(name, func(t *testing.T) {
			got := Review(contract, actual, mappings)
			if got.Status != domain.BindingStatusBlocked || len(got.Problems) == 0 {
				t.Fatalf("unsafe mapping was accepted: %+v", got)
			}
		})
	}
}

func TestApplyAllowsSimultaneousSwapsButNotOverwrites(t *testing.T) {
	actual := &domain.Dataset{ID: "input", Columns: []domain.Column{{Name: "a"}, {Name: "b"}},
		Rows: []domain.Row{{"a": "first", "b": "second"}}, RowCount: 1}
	contract := domain.InputContract{ID: "main", Schema: []domain.ColumnContract{{Name: "a", Required: true}, {Name: "b", Required: true}}}
	approved := Review(contract, actual, []domain.ColumnMapping{{ExpectedName: "a", ActualName: "b"}, {ExpectedName: "b", ActualName: "a"}})
	got, err := Apply(contract, actual, approved)
	if err != nil || got.Rows[0]["a"] != "second" || got.Rows[0]["b"] != "first" {
		t.Fatalf("swap: %+v, %v", got, err)
	}
	contract.Schema = contract.Schema[:1]
	approved = Review(contract, actual, []domain.ColumnMapping{{ExpectedName: "a", ActualName: "b"}})
	if approved.Status != domain.BindingStatusBlocked {
		t.Fatalf("mapping overwrites unmapped original a: %+v", approved)
	}
}

func TestApplyRejectsStaleApprovalsAndIncompleteRows(t *testing.T) {
	contract := domain.InputContract{ID: "main", Schema: []domain.ColumnContract{{Name: "name", Required: true}}}
	actual := &domain.Dataset{ID: "input", Columns: []domain.Column{{Name: "name"}}, Rows: []domain.Row{{"name": "Alice"}}, RowCount: 1}
	approved := Match(contract, actual)
	approved.DatasetID = "other-input"
	if _, err := Apply(contract, actual, approved); err == nil {
		t.Fatal("accepted approval from another input")
	}
	approved = Match(contract, actual)
	actual.RowCount = 2
	if _, err := Apply(contract, actual, approved); err == nil {
		t.Fatal("accepted incomplete rows")
	}
}
