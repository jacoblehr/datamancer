package binding

import (
	"testing"

	"datamancer/src/backend/domain"
)

func TestMatchRequiresReviewForEveryFuzzyMapping(t *testing.T) {
	contract := domain.InputContract{ID: "main"}
	actual := &domain.Dataset{ID: "next-month"}
	for _, name := range []string{"a", "b", "c", "d", "customerID"} {
		contract.Schema = append(contract.Schema, domain.ColumnContract{Name: name, Type: domain.ColumnTypeString, Required: true})
		actual.Columns = append(actual.Columns, domain.Column{Name: name, Type: domain.ColumnTypeString})
	}
	actual.Columns[4].Name = "customer_id"
	got := Match(contract, actual)
	if got.Status != domain.BindingStatusNeedsReview || got.ColumnMappings[4].Missing {
		t.Fatalf("a fuzzy match must be reviewable, not averaged away: %+v", got)
	}
}

func TestMatchBlocksIncompatibleTypes(t *testing.T) {
	contract := domain.InputContract{ID: "main", Schema: []domain.ColumnContract{{Name: "amount", Type: domain.ColumnTypeFloat, Required: true}}}
	for _, test := range []struct {
		typ  domain.ColumnType
		want domain.BindingStatus
	}{
		{domain.ColumnTypeFloat, domain.BindingStatusReady},
		{domain.ColumnTypeInteger, domain.BindingStatusReady},
		{domain.ColumnTypeString, domain.BindingStatusBlocked},
		{domain.ColumnTypeUnknown, domain.BindingStatusBlocked},
	} {
		t.Run(string(test.typ), func(t *testing.T) {
			actual := &domain.Dataset{ID: "input", Columns: []domain.Column{{Name: "amount", Type: test.typ}}}
			got := Match(contract, actual)
			if got.Status != test.want {
				t.Fatalf("binding = %+v, want status %s", got, test.want)
			}
		})
	}
}

func TestMatchAllowsMissingOptionalColumns(t *testing.T) {
	contract := domain.InputContract{ID: "main", Schema: []domain.ColumnContract{
		{Name: "name", Required: true}, {Name: "note"}, {Name: "region"},
	}}
	actual := &domain.Dataset{ID: "input", Columns: []domain.Column{{Name: "name", Type: domain.ColumnTypeString}}}
	if got := Match(contract, actual); got.Status != domain.BindingStatusReady {
		t.Fatalf("optional omissions should not block or require approval: %+v", got)
	}
}

func TestMatchDoesNotChooseAmbiguousColumns(t *testing.T) {
	contract := domain.InputContract{ID: "main", Schema: []domain.ColumnContract{{Name: "email", Required: true}}}
	actual := &domain.Dataset{ID: "input", Columns: []domain.Column{{Name: "Email"}, {Name: "EMAIL"}}}
	got := Match(contract, actual)
	if got.Status == domain.BindingStatusReady || got.ColumnMappings[0].ActualName != "" {
		t.Fatalf("ambiguous input must not silently choose a column: %+v", got)
	}
}

func TestMatchRejectsReusedSourceColumns(t *testing.T) {
	contract := domain.InputContract{ID: "main", Schema: []domain.ColumnContract{
		{Name: "name", Aliases: []string{"customer"}, Required: true},
		{Name: "contact", Aliases: []string{"customer"}, Required: true},
	}}
	actual := &domain.Dataset{ID: "input", Columns: []domain.Column{{Name: "customer"}}}
	if got := Match(contract, actual); got.Status == domain.BindingStatusReady {
		t.Fatalf("a source column cannot silently satisfy two expected columns: %+v", got)
	}
}

func TestTokenSimilarityIsSetBased(t *testing.T) {
	if got := tokenSimilarity([]string{"email", "email"}, []string{"email"}); got != 1 {
		t.Fatalf("duplicate tokens changed similarity: %f", got)
	}
}
