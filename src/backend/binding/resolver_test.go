package binding

import (
	"testing"

	"datamancer/src/backend/domain"
)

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

func TestReviewRejectsMappingsThatOverwriteColumns(t *testing.T) {
	actual := &domain.Dataset{ID: "input", Columns: []domain.Column{{Name: "a"}, {Name: "b"}}}
	contract := domain.InputContract{ID: "main", Schema: []domain.ColumnContract{{Name: "a", Required: true}, {Name: "b", Required: true}}}
	if swap := Review(contract, actual, []domain.ColumnMapping{{ExpectedName: "a", ActualName: "b"}, {ExpectedName: "b", ActualName: "a"}}); swap.Status != domain.BindingStatusReady {
		t.Fatalf("simultaneous swap rejected: %+v", swap)
	}
	contract.Schema = contract.Schema[:1]
	if approved := Review(contract, actual, []domain.ColumnMapping{{ExpectedName: "a", ActualName: "b"}}); approved.Status != domain.BindingStatusBlocked {
		t.Fatalf("mapping overwrites unmapped original a: %+v", approved)
	}
}

// A string contract column binds to any inferred type (binding casts it to
// text); other declared types still have to match.
func TestStringContractAcceptsAnyInferredType(t *testing.T) {
	contract := domain.InputContract{ID: "main", Schema: []domain.ColumnContract{
		{Name: "account", Type: domain.ColumnTypeString, Required: true},
		{Name: "count", Type: domain.ColumnTypeInteger, Required: true},
	}}
	actual := &domain.Dataset{ID: "input", Columns: []domain.Column{
		{Name: "account", Type: domain.ColumnTypeInteger}, {Name: "count", Type: domain.ColumnTypeInteger},
	}}
	if got := Match(contract, actual); got.Status != domain.BindingStatusReady {
		t.Fatalf("string contract over an integer column: %+v", got)
	}
	actual.Columns[1].Type = domain.ColumnTypeString
	if got := Match(contract, actual); got.Status != domain.BindingStatusBlocked {
		t.Fatalf("integer contract over a text column must block: %+v", got)
	}
}

// A renamed column that matching cannot pair must be named with the remedy.
func TestUnmappedRequiredColumnNamesCandidatesAndAliases(t *testing.T) {
	contract := domain.InputContract{Schema: []domain.ColumnContract{{Name: "id", Required: true}, {Name: "email", Required: true}}}
	actual := &domain.Dataset{Columns: []domain.Column{{Name: "id"}, {Name: "e_mail"}, {Name: "city"}}}
	got := Review(contract, actual, []domain.ColumnMapping{{ExpectedName: "id", ActualName: "id"}})
	want := "required column \"email\" is not mapped (unmapped columns in this file: \"e_mail\", \"city\"). If one of them is \"email\" under another name, add it as an alias (Contract > email > Aliases, or `aliases:` in the recipe)"
	if len(got.Problems) != 1 || got.Problems[0] != want {
		t.Fatalf("problems: %q", got.Problems)
	}
}
