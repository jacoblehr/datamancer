package catalog

import (
	"os"
	"testing"
)

// A nonblank rule validates like the other checks, and the checks that
// recipes already use keep validating unchanged.
func TestAssertChecksValidateForRecipesAndCLI(t *testing.T) {
	valid := map[string]string{
		"unique":    "op: assert\n    params: {check: unique, columns: [id]}",
		"not_null":  "op: assert\n    params: {check: not_null, column: email, minPercent: 80}",
		"nonblank":  "op: assert\n    params: {check: nonblank, column: email}",
		"row_count": "op: assert\n    params: {check: row_count, max: 5}",
	}
	for name, body := range valid {
		if report := Validate(step(body)); !report.Valid {
			t.Errorf("%s: want valid, got %+v", name, report.Errors)
		}
	}
	invalid := map[string]string{
		"nonblank without a column": "op: assert\n    params: {check: nonblank}",
		"unknown check":             "op: assert\n    params: {check: blank, column: email}",
	}
	for name, body := range invalid {
		if report := Validate(step(body)); report.Valid {
			t.Errorf("%s: want invalid", name)
		}
	}
}

// A shipped recipe that uses not_null still validates after the change.
func TestShippedNotNullRecipeStillValidates(t *testing.T) {
	text, err := os.ReadFile("../../../examples/sample-inventory/reorder.recipe.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if report := Validate(string(text)); !report.Valid {
		t.Fatalf("reorder recipe: %+v", report.Errors)
	}
}
