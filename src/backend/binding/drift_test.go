package binding

import (
	"strings"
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

func TestCompareStatsNullRateThreshold(t *testing.T) {
	before := &domain.InputStats{Rows: 340, Columns: []domain.ColumnStats{{Name: "value", Nulls: 102}}}
	after := &domain.InputStats{Rows: 460, Columns: []domain.ColumnStats{{Name: "value", Nulls: 184}}}
	if warnings := CompareStats(before, after); len(warnings) > 0 {
		t.Fatalf("exactly ten percentage points is not drift: %v", warnings)
	}
	after.Columns[0].Nulls++
	if warnings := CompareStats(before, after); len(warnings) != 1 || warnings[0].Kind != domain.DriftKindNullRateChange {
		t.Fatalf("above ten percentage points should yield only null-rate drift: %v", warnings)
	}
}

func TestDriftPoliciesAndTrimmedValues(t *testing.T) {
	prev := &domain.InputStats{Rows: 10, Columns: []domain.ColumnStats{
		{Name: "region", Type: domain.ColumnTypeString, Values: []string{"North ", "South"}},
		{Name: "customer", Type: domain.ColumnTypeString, Values: []string{"Ada"}},
		{Name: "note", Type: domain.ColumnTypeString, Values: []string{"a"}},
	}}
	curr := &domain.InputStats{Rows: 10, Columns: []domain.ColumnStats{
		{Name: "region", Type: domain.ColumnTypeString, Values: []string{"Central", "North", "South"}},
		{Name: "customer", Type: domain.ColumnTypeString, Nulls: 9, Values: []string{"Bob"}},
		{Name: "note", Type: domain.ColumnTypeString, Values: []string{"b"}},
	}}
	all := CompareStats(prev, curr)
	contract := &domain.InputContract{Schema: []domain.ColumnContract{
		{Name: "region"}, {Name: "customer", Drift: domain.DriftStats}, {Name: "note", Drift: domain.DriftIgnore},
	}}
	kept := ApplyDriftPolicies(all, contract)
	var got []string
	for _, w := range kept {
		got = append(got, w.Column+":"+string(w.Kind))
	}
	// Trimmed "North " is not new; stats-only keeps the null-rate warning
	// but drops new values; ignore drops everything for the column.
	want := []string{"customer:" + string(domain.DriftKindNullRateChange), "region:" + string(domain.DriftKindNewEnumValues)}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("kept %v, want %v (all: %+v)", got, want, all)
	}
	if len(kept[1].After.([]string)) != 1 {
		t.Fatalf("trimmed baseline values reported as new: %v", kept[1].After)
	}
	if err := ValidateContract(domain.InputContract{ID: "main", Schema: []domain.ColumnContract{{Name: "a", Type: domain.ColumnTypeString, Drift: "sometimes"}}}); err == nil {
		t.Fatal("unknown drift policy accepted")
	}
}
