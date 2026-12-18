package server

import (
	"testing"

	"datamancer/src/backend/domain"
)

func TestGateSummaryIsPlain(t *testing.T) {
	for _, tc := range []struct {
		triggers []domain.CompareGateTrigger
		want     string
	}{
		{nil, "The comparison's findings held back the output"},
		{[]domain.CompareGateTrigger{{Category: domain.CompareMissing, Count: 1}}, "1 missing record held back the output"},
		{[]domain.CompareGateTrigger{
			{Category: domain.CompareValueDiscrepancy, Count: 3},
			{Category: domain.CompareMissing, Count: 2},
			{Category: domain.CompareDuplicateKey, Count: 1},
		}, "3 value differences, 2 missing records and 1 duplicate key held back the output"},
	} {
		if got := gateSummary(tc.triggers); got != tc.want {
			t.Errorf("gateSummary = %q, want %q", got, tc.want)
		}
	}
}
