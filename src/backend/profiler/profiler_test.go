package profiler

import (
	"testing"

	"datamancer/src/backend/domain"
)

func TestInferTypeNeedsEvidence(t *testing.T) {
	for _, tc := range []struct {
		name    string
		summary ColumnSummary
		want    domain.ColumnType
	}{
		{"one float is a float, not a boolean", ColumnSummary{NonEmpty: 1, Floats: 1}, domain.ColumnTypeFloat},
		{"one word is text", ColumnSummary{NonEmpty: 1}, domain.ColumnTypeString},
		{"nine in ten booleans", ColumnSummary{NonEmpty: 10, Bools: 9}, domain.ColumnTypeBoolean},
		{"under 90% booleans", ColumnSummary{NonEmpty: 15, Bools: 13}, domain.ColumnTypeString},
		{"no values", ColumnSummary{}, domain.ColumnTypeUnknown},
	} {
		if got := inferType(&tc.summary); got != tc.want {
			t.Errorf("%s: inferType = %s, want %s", tc.name, got, tc.want)
		}
	}
}
