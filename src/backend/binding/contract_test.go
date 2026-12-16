package binding

import (
	"strings"
	"testing"

	"datamancer/src/backend/domain"
)

func TestValidateContract(t *testing.T) {
	valid := domain.InputContract{ID: "main", Schema: []domain.ColumnContract{
		{Name: "name", Type: domain.ColumnTypeString, Required: true, Aliases: []string{"customer_name", "Customer"}},
		{Name: "amount", Type: domain.ColumnTypeFloat},
	}}
	if err := ValidateContract(valid); err != nil {
		t.Fatalf("valid contract rejected: %v", err)
	}
	for name, schema := range map[string][]domain.ColumnContract{
		"empty name":            {{Name: " "}},
		"duplicate name":        {{Name: "a"}, {Name: "A"}},
		"unknown type":          {{Name: "a", Type: "money"}},
		"empty alias":           {{Name: "a", Aliases: []string{""}}},
		"alias equals column":   {{Name: "a", Aliases: []string{"b"}}, {Name: "b"}},
		"alias shared":          {{Name: "a", Aliases: []string{"x"}}, {Name: "b", Aliases: []string{"X"}}},
		"alias repeated":        {{Name: "a", Aliases: []string{"x", "x"}}},
		"alias equals own name": {{Name: "a", Aliases: []string{"A"}}},
	} {
		if err := ValidateContract(domain.InputContract{ID: "main", Schema: schema}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := ValidateContract(domain.InputContract{}); err == nil {
		t.Error("missing id accepted")
	}
}

func TestValidateContractEmptiedValuesLimit(t *testing.T) {
	for _, limit := range []int64{-1, 0, 1} {
		contract := domain.InputContract{ID: "main", Schema: []domain.ColumnContract{
			{Name: "amount", Type: domain.ColumnTypeFloat, MaxEmptied: &limit},
		}}
		err := ValidateContract(contract)
		if limit < 0 {
			if err == nil || !strings.Contains(err.Error(), "emptied-values limit cannot be negative") {
				t.Errorf("limit %d: expected negative-limit error, got %v", limit, err)
			}
		} else if err != nil {
			t.Errorf("limit %d: %v", limit, err)
		}
	}
}
