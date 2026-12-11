package binding

import (
	"testing"

	"refinery/src/backend/domain"
)

func f(v float64) *float64 { return &v }

func TestCompareStatsReportsEachKindOfDrift(t *testing.T) {
	prev := &domain.InputStats{Rows: 100, Columns: []domain.ColumnStats{
		{Name: "status", Type: domain.ColumnTypeString, Nulls: 0, Distinct: 2, Values: []string{"active", "inactive"}},
		{Name: "amount", Type: domain.ColumnTypeFloat, Nulls: 5, Mean: f(10), StdDev: f(2)},
		{Name: "code", Type: domain.ColumnTypeInteger},
		{Name: "gone", Type: domain.ColumnTypeString},
		{Name: "stable", Type: domain.ColumnTypeString, Values: []string{"a"}},
	}}
	curr := &domain.InputStats{Rows: 200, Columns: []domain.ColumnStats{
		{Name: "status", Type: domain.ColumnTypeString, Nulls: 0, Distinct: 3, Values: []string{"active", "inactive", "suspended"}},
		{Name: "amount", Type: domain.ColumnTypeFloat, Nulls: 60, Mean: f(100), StdDev: f(2)},
		{Name: "code", Type: domain.ColumnTypeString},
		{Name: "extra", Type: domain.ColumnTypeString},
		{Name: "stable", Type: domain.ColumnTypeString, Values: []string{"a"}},
	}}
	kinds := map[string]domain.DriftKind{}
	for _, w := range CompareStats(prev, curr) {
		kinds[w.Column+"/"+string(w.Kind)] = w.Kind
	}
	for _, want := range []string{"/row_count_change", "status/new_enum_values", "amount/null_rate_change",
		"amount/distribution_change", "code/type_change", "extra/column_added", "gone/column_removed"} {
		if _, ok := kinds[want]; !ok {
			t.Errorf("missing %s in %v", want, kinds)
		}
	}
	if len(kinds) != 7 {
		t.Errorf("unexpected warnings: %v", kinds)
	}
	if got := CompareStats(prev, prev); len(got) != 0 {
		t.Errorf("identical inputs drifted: %v", got)
	}
	if CompareStats(nil, curr) != nil {
		t.Error("first run has nothing to compare")
	}
}
