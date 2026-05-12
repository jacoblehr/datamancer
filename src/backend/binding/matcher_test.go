package binding_test

import (
	"testing"

	"refinery/src/backend/binding"
	"refinery/src/backend/domain"
)

// ── helpers ──────────────────────────────────────────────────────────────────

func makeDataset(names ...string) *domain.Dataset {
	cols := make([]domain.Column, len(names))
	for i, n := range names {
		cols[i] = domain.Column{Name: n}
	}
	return &domain.Dataset{Columns: cols, RowCount: 10}
}

func contract(required bool, names ...string) domain.InputContract {
	schema := make([]domain.ColumnContract, len(names))
	for i, n := range names {
		schema[i] = domain.ColumnContract{Name: n, Required: required}
	}
	return domain.InputContract{ID: "c1", Schema: schema}
}

// ── Match tests ───────────────────────────────────────────────────────────────

func TestMatch_ExactMatch(t *testing.T) {
	c := contract(true, "email", "name")
	ds := makeDataset("email", "name")
	b := binding.Match(c, ds)

	if b.Status != domain.BindingStatusReady {
		t.Fatalf("status = %q, want ready", b.Status)
	}
	if b.Confidence < 0.99 {
		t.Fatalf("confidence = %f, want ~1.0", b.Confidence)
	}
	for _, m := range b.ColumnMappings {
		if m.Missing {
			t.Fatalf("column %q should not be missing", m.ExpectedName)
		}
		if m.Reason != "exact_match" {
			t.Fatalf("column %q reason = %q, want exact_match", m.ExpectedName, m.Reason)
		}
	}
}

func TestMatch_CaseInsensitiveExactMatch(t *testing.T) {
	c := contract(true, "Email")
	ds := makeDataset("email")
	b := binding.Match(c, ds)
	if b.Status != domain.BindingStatusReady {
		t.Fatalf("status = %q, want ready", b.Status)
	}
	if b.ColumnMappings[0].ActualName != "email" {
		t.Fatalf("actualName = %q, want email", b.ColumnMappings[0].ActualName)
	}
}

func TestMatch_AliasMatch(t *testing.T) {
	c := domain.InputContract{
		ID: "c1",
		Schema: []domain.ColumnContract{
			{Name: "email_address", Aliases: []string{"email"}, Required: true},
		},
	}
	ds := makeDataset("email")
	b := binding.Match(c, ds)
	if b.Status != domain.BindingStatusReady {
		t.Fatalf("status = %q, want ready", b.Status)
	}
	if b.ColumnMappings[0].Reason != "alias_match" {
		t.Fatalf("reason = %q, want alias_match", b.ColumnMappings[0].Reason)
	}
}

func TestMatch_FuzzyMatch(t *testing.T) {
	// "customer_name" tokenizes to ["customer", "name"]
	// "customer_nm"   tokenizes to ["customer", "nm"]
	// Jaccard: 1 match ("customer") out of union 3 → 0.333 < 0.6, so no fuzzy match.
	// Use a pair with higher overlap: "first_name" vs "firstname"
	// "first_name" → ["first", "name"], "first_name_col" → ["first", "name", "col"]
	// Jaccard: 2/3 ≈ 0.667 ≥ 0.6
	c := contract(false, "first_name")
	ds := makeDataset("first_name_col")
	b := binding.Match(c, ds)
	// fuzzy match should fire
	if b.ColumnMappings[0].Missing {
		t.Fatal("expected a fuzzy match, got missing")
	}
	if b.ColumnMappings[0].Reason != "fuzzy_match" {
		t.Fatalf("reason = %q, want fuzzy_match", b.ColumnMappings[0].Reason)
	}
}

func TestMatch_RequiredColumnMissing_Blocked(t *testing.T) {
	c := contract(true, "critical_col")
	ds := makeDataset("other_col")
	b := binding.Match(c, ds)
	if b.Status != domain.BindingStatusBlocked {
		t.Fatalf("status = %q, want blocked", b.Status)
	}
	if !b.ColumnMappings[0].Missing {
		t.Fatal("expected mapping to be marked missing")
	}
}

func TestMatch_OptionalColumnMissing_NeedsReview(t *testing.T) {
	c := contract(false, "optional_col")
	ds := makeDataset("other_col")
	b := binding.Match(c, ds)
	// Optional missing = confidence 0.5 → needs_review
	if b.Status != domain.BindingStatusNeedsReview {
		t.Fatalf("status = %q, want needs_review", b.Status)
	}
}

func TestMatch_EmptySchema(t *testing.T) {
	c := domain.InputContract{ID: "c1", Schema: nil}
	ds := makeDataset("col1")
	b := binding.Match(c, ds)
	if b.Confidence != 0 {
		t.Fatalf("confidence = %f, want 0 for empty schema", b.Confidence)
	}
}

func TestMatch_ConfidenceAveraging(t *testing.T) {
	// One exact match + one missing optional → avg = (1.0 + 0.5) / 2 = 0.75
	c := domain.InputContract{
		ID: "c1",
		Schema: []domain.ColumnContract{
			{Name: "present", Required: true},
			{Name: "absent", Required: false},
		},
	}
	ds := makeDataset("present")
	b := binding.Match(c, ds)
	// status: absent is optional-missing (confidence 0.5), present matched → avg = 0.75
	if b.Confidence < 0.74 || b.Confidence > 0.76 {
		t.Fatalf("confidence = %f, want ~0.75", b.Confidence)
	}
	if b.Status != domain.BindingStatusNeedsReview {
		t.Fatalf("status = %q, want needs_review", b.Status)
	}
}

// ── DetectDrift tests ─────────────────────────────────────────────────────────

func makeDatasetWithColumn(name string, nullCount int64, rowCount int64, colType domain.ColumnType) *domain.Dataset {
	return &domain.Dataset{
		RowCount: rowCount,
		Columns: []domain.Column{
			{Name: name, NullCount: nullCount, Type: colType},
		},
	}
}

func TestDetectDrift_NullRateIncrease(t *testing.T) {
	prev := makeDatasetWithColumn("email", 0, 10, domain.ColumnTypeString)
	curr := makeDatasetWithColumn("email", 5, 10, domain.ColumnTypeString)
	mappings := []domain.ColumnMapping{
		{ExpectedName: "email", ActualName: "email"},
	}
	warnings := binding.DetectDrift(prev, curr, mappings)
	if len(warnings) != 1 {
		t.Fatalf("expected 1 warning, got %d", len(warnings))
	}
	if warnings[0].Kind != domain.DriftKindNullRateChange {
		t.Fatalf("kind = %q, want null_rate_change", warnings[0].Kind)
	}
}

func TestDetectDrift_NullRateDecrease_NoWarning(t *testing.T) {
	prev := makeDatasetWithColumn("email", 5, 10, domain.ColumnTypeString)
	curr := makeDatasetWithColumn("email", 0, 10, domain.ColumnTypeString)
	mappings := []domain.ColumnMapping{
		{ExpectedName: "email", ActualName: "email"},
	}
	warnings := binding.DetectDrift(prev, curr, mappings)
	if len(warnings) != 0 {
		t.Fatalf("expected 0 warnings for decreasing null rate, got %d", len(warnings))
	}
}

func TestDetectDrift_TypeChange(t *testing.T) {
	prev := makeDatasetWithColumn("amount", 0, 10, domain.ColumnTypeInteger)
	curr := makeDatasetWithColumn("amount", 0, 10, domain.ColumnTypeString)
	mappings := []domain.ColumnMapping{
		{ExpectedName: "amount", ActualName: "amount"},
	}
	warnings := binding.DetectDrift(prev, curr, mappings)
	if len(warnings) != 1 {
		t.Fatalf("expected 1 warning, got %d", len(warnings))
	}
	if warnings[0].Kind != domain.DriftKindTypeChange {
		t.Fatalf("kind = %q, want type_change", warnings[0].Kind)
	}
}

func TestDetectDrift_UnknownTypeNoWarning(t *testing.T) {
	prev := makeDatasetWithColumn("col", 0, 10, domain.ColumnTypeUnknown)
	curr := makeDatasetWithColumn("col", 0, 10, domain.ColumnTypeString)
	mappings := []domain.ColumnMapping{
		{ExpectedName: "col", ActualName: "col"},
	}
	warnings := binding.DetectDrift(prev, curr, mappings)
	// ColumnTypeUnknown on prev should not trigger a type_change warning
	for _, w := range warnings {
		if w.Kind == domain.DriftKindTypeChange {
			t.Fatal("should not emit type_change when prev type is unknown")
		}
	}
}

func TestDetectDrift_MissingMappingSkipped(t *testing.T) {
	prev := makeDatasetWithColumn("col", 0, 10, domain.ColumnTypeString)
	curr := makeDatasetWithColumn("col", 5, 10, domain.ColumnTypeString)
	mappings := []domain.ColumnMapping{
		{ExpectedName: "col", ActualName: "col", Missing: true},
	}
	warnings := binding.DetectDrift(prev, curr, mappings)
	if len(warnings) != 0 {
		t.Fatalf("expected 0 warnings for missing mapping, got %d", len(warnings))
	}
}

func TestDetectDrift_WarningsSortedByColumn(t *testing.T) {
	prev := &domain.Dataset{
		RowCount: 10,
		Columns: []domain.Column{
			{Name: "aaa", NullCount: 0, Type: domain.ColumnTypeString},
			{Name: "zzz", NullCount: 0, Type: domain.ColumnTypeString},
		},
	}
	curr := &domain.Dataset{
		RowCount: 10,
		Columns: []domain.Column{
			{Name: "aaa", NullCount: 5, Type: domain.ColumnTypeString},
			{Name: "zzz", NullCount: 5, Type: domain.ColumnTypeString},
		},
	}
	mappings := []domain.ColumnMapping{
		{ExpectedName: "zzz", ActualName: "zzz"},
		{ExpectedName: "aaa", ActualName: "aaa"},
	}
	warnings := binding.DetectDrift(prev, curr, mappings)
	if len(warnings) != 2 {
		t.Fatalf("expected 2 warnings, got %d", len(warnings))
	}
	if warnings[0].Column != "aaa" {
		t.Fatalf("first warning column = %q, want aaa (sorted)", warnings[0].Column)
	}
}
