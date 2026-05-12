package profiler_test

import (
	"math"
	"testing"

	"refinery/src/backend/domain"
	"refinery/src/backend/profiler"
)

// ── helpers ───────────────────────────────────────────────────────────────────

func makeDS(name string, cols []domain.Column, rows []domain.Row) *domain.Dataset {
	return &domain.Dataset{
		ID:       "ds-1",
		Name:     name,
		Columns:  cols,
		Rows:     rows,
		RowCount: int64(len(rows)),
	}
}

func col(name string, nullCount, uniqueCount int64) domain.Column {
	return domain.Column{Name: name, NullCount: nullCount, UniqueCount: uniqueCount}
}

// ── Profile basics ────────────────────────────────────────────────────────────

func TestProfile_ReturnsProfileForEveryColumn(t *testing.T) {
	ds := makeDS("test", []domain.Column{
		col("name", 0, 3),
		col("age", 0, 3),
	}, []domain.Row{
		{"name": "Alice", "age": "30"},
		{"name": "Bob", "age": "25"},
		{"name": "Charlie", "age": "35"},
	})

	p := profiler.Profile(ds)
	if p.DatasetID != "ds-1" {
		t.Fatalf("DatasetID = %q, want ds-1", p.DatasetID)
	}
	if len(p.ColumnProfiles) != 2 {
		t.Fatalf("ColumnProfiles len = %d, want 2", len(p.ColumnProfiles))
	}
}

func TestProfile_EmptyDataset(t *testing.T) {
	ds := makeDS("empty", []domain.Column{col("x", 0, 0)}, nil)
	p := profiler.Profile(ds)
	if len(p.ColumnProfiles) != 1 {
		t.Fatalf("expected 1 column profile, got %d", len(p.ColumnProfiles))
	}
}

func TestProfile_NullRateCalculation(t *testing.T) {
	ds := makeDS("test", []domain.Column{col("email", 2, 3)}, []domain.Row{
		{"email": "a@b.com"},
		{"email": nil},
		{"email": "c@d.com"},
		{"email": nil},
		{"email": "e@f.com"},
	})
	p := profiler.Profile(ds)
	cp := p.ColumnProfiles[0]
	if math.Abs(cp.NullRate-0.4) > 0.001 {
		t.Fatalf("NullRate = %f, want 0.4", cp.NullRate)
	}
}

func TestProfile_NumericStats(t *testing.T) {
	rows := []domain.Row{
		{"score": "10"},
		{"score": "20"},
		{"score": "30"},
		{"score": "40"},
		{"score": "50"},
	}
	ds := makeDS("test", []domain.Column{col("score", 0, 5)}, rows)
	p := profiler.Profile(ds)
	cp := p.ColumnProfiles[0]

	if cp.Mean == nil {
		t.Fatal("expected Mean to be set for numeric column")
	}
	if math.Abs(*cp.Mean-30.0) > 0.001 {
		t.Fatalf("Mean = %f, want 30", *cp.Mean)
	}
	if cp.Median == nil {
		t.Fatal("expected Median to be set")
	}
	if math.Abs(*cp.Median-30.0) > 0.001 {
		t.Fatalf("Median = %f, want 30", *cp.Median)
	}
}

func TestProfile_StringColumnHasLengthStats(t *testing.T) {
	rows := []domain.Row{
		{"name": "Ada"},
		{"name": "Grace"},
		{"name": "Margaret"},
	}
	ds := makeDS("test", []domain.Column{col("name", 0, 3)}, rows)
	p := profiler.Profile(ds)
	cp := p.ColumnProfiles[0]
	if cp.StringLengthStats == nil {
		t.Fatal("expected StringLengthStats for string column")
	}
	if cp.StringLengthStats.Min != 3 {
		t.Fatalf("Min length = %d, want 3", cp.StringLengthStats.Min)
	}
	if cp.StringLengthStats.Max != 8 {
		t.Fatalf("Max length = %d, want 8 (Margaret)", cp.StringLengthStats.Max)
	}
}

func TestProfile_CandidateKeys(t *testing.T) {
	rows := []domain.Row{
		{"id": "1", "status": "A"},
		{"id": "2", "status": "A"},
		{"id": "3", "status": "B"},
	}
	ds := makeDS("test",
		[]domain.Column{
			{Name: "id", NullCount: 0, UniqueCount: 3},
			{Name: "status", NullCount: 0, UniqueCount: 2},
		},
		rows,
	)
	p := profiler.Profile(ds)
	if len(p.CandidateKeys) != 1 || p.CandidateKeys[0] != "id" {
		t.Fatalf("CandidateKeys = %v, want [id]", p.CandidateKeys)
	}
}

func TestProfile_DuplicateRowDetection(t *testing.T) {
	rows := []domain.Row{
		{"name": "Ada", "age": "30"},
		{"name": "Bob", "age": "25"},
		{"name": "Ada", "age": "30"}, // duplicate
	}
	ds := makeDS("test",
		[]domain.Column{col("name", 0, 2), col("age", 0, 2)},
		rows,
	)
	p := profiler.Profile(ds)
	if p.DuplicateRows != 1 {
		t.Fatalf("DuplicateRows = %d, want 1", p.DuplicateRows)
	}
}

// ── Issue detection ───────────────────────────────────────────────────────────

func TestProfile_HighNullRateIssue(t *testing.T) {
	rows := make([]domain.Row, 10)
	for i := 0; i < 10; i++ {
		rows[i] = domain.Row{"email": nil}
	}
	ds := makeDS("test", []domain.Column{col("email", 10, 0)}, rows)
	p := profiler.Profile(ds)

	found := false
	for _, issue := range p.Issues {
		if issue.Type == domain.IssueTypeHighNullRate && issue.Column == "email" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected high_null_rate issue for fully-null column")
	}
}

func TestProfile_DuplicateRowsIssue(t *testing.T) {
	rows := []domain.Row{
		{"a": "1"},
		{"a": "1"},
		{"a": "1"},
	}
	ds := makeDS("test", []domain.Column{col("a", 0, 1)}, rows)
	p := profiler.Profile(ds)

	found := false
	for _, issue := range p.Issues {
		if issue.Type == domain.IssueTypeDuplicateRows {
			found = true
		}
	}
	if !found {
		t.Fatal("expected duplicate_rows issue")
	}
}

func TestProfile_InvalidEmailIssue(t *testing.T) {
	// Need email pattern to be detected (≥50% valid emails) but not all valid (<95%).
	// 4 valid out of 5 = 80% → email pattern fires, and coverage < 95% → invalid_email issue fires.
	rows := []domain.Row{
		{"email": "alice@example.com"},
		{"email": "bob@example.com"},
		{"email": "carol@example.com"},
		{"email": "dave@example.com"},
		{"email": "bad-email"},
	}
	ds := makeDS("test", []domain.Column{col("email", 0, 5)}, rows)
	p := profiler.Profile(ds)

	found := false
	for _, issue := range p.Issues {
		if issue.Type == domain.IssueTypeInvalidEmail && issue.Column == "email" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected invalid_email issue; issues = %#v", p.Issues)
	}
}

func TestProfile_WhitespaceIssue(t *testing.T) {
	rows := []domain.Row{
		{"name": "  Alice"},
		{"name": " Bob  "},
		{"name": "Charlie  "},
	}
	ds := makeDS("test", []domain.Column{col("name", 0, 3)}, rows)
	p := profiler.Profile(ds)

	found := false
	for _, issue := range p.Issues {
		if issue.Type == domain.IssueTypeLeadingTrailing && issue.Column == "name" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected leading_trailing_whitespace issue; issues = %#v", p.Issues)
	}
}

// ── Pattern detection ─────────────────────────────────────────────────────────

func TestProfile_EmailPattern(t *testing.T) {
	rows := []domain.Row{
		{"contact": "alice@example.com"},
		{"contact": "bob@test.org"},
		{"contact": "charlie@domain.net"},
	}
	ds := makeDS("test", []domain.Column{col("contact", 0, 3)}, rows)
	p := profiler.Profile(ds)

	cp := p.ColumnProfiles[0]
	found := false
	for _, pat := range cp.Patterns {
		if pat.Pattern == "email" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected email pattern to be detected")
	}
}

func TestProfile_ISODatePattern(t *testing.T) {
	rows := []domain.Row{
		{"created_at": "2024-01-15"},
		{"created_at": "2024-02-20"},
		{"created_at": "2024-03-01"},
	}
	ds := makeDS("test", []domain.Column{col("created_at", 0, 3)}, rows)
	p := profiler.Profile(ds)

	cp := p.ColumnProfiles[0]
	found := false
	for _, pat := range cp.Patterns {
		if pat.Pattern == "iso_date" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected iso_date pattern to be detected")
	}
}

// ── Type inference ────────────────────────────────────────────────────────────

func TestProfile_InfersIntegerType(t *testing.T) {
	rows := []domain.Row{
		{"count": "1"},
		{"count": "2"},
		{"count": "100"},
	}
	ds := makeDS("test", []domain.Column{col("count", 0, 3)}, rows)
	p := profiler.Profile(ds)
	if p.ColumnProfiles[0].InferredType != domain.ColumnTypeInteger {
		t.Fatalf("inferred = %q, want integer", p.ColumnProfiles[0].InferredType)
	}
}

func TestProfile_InfersFloatType(t *testing.T) {
	rows := []domain.Row{
		{"price": "9.99"},
		{"price": "14.50"},
		{"price": "3.14"},
	}
	ds := makeDS("test", []domain.Column{col("price", 0, 3)}, rows)
	p := profiler.Profile(ds)
	if p.ColumnProfiles[0].InferredType != domain.ColumnTypeFloat {
		t.Fatalf("inferred = %q, want float", p.ColumnProfiles[0].InferredType)
	}
}

func TestProfile_InfersBooleanType(t *testing.T) {
	rows := []domain.Row{
		{"active": "true"},
		{"active": "false"},
		{"active": "yes"},
	}
	ds := makeDS("test", []domain.Column{col("active", 0, 3)}, rows)
	p := profiler.Profile(ds)
	if p.ColumnProfiles[0].InferredType != domain.ColumnTypeBoolean {
		t.Fatalf("inferred = %q, want boolean", p.ColumnProfiles[0].InferredType)
	}
}

func TestProfile_InfersDateType(t *testing.T) {
	rows := []domain.Row{
		{"dob": "2000-01-01"},
		{"dob": "1990-06-15"},
		{"dob": "1985-12-25"},
	}
	ds := makeDS("test", []domain.Column{col("dob", 0, 3)}, rows)
	p := profiler.Profile(ds)
	if p.ColumnProfiles[0].InferredType != domain.ColumnTypeDate {
		t.Fatalf("inferred = %q, want date", p.ColumnProfiles[0].InferredType)
	}
}

// ── Distribution ──────────────────────────────────────────────────────────────

func TestProfile_NumericDistributionHasBins(t *testing.T) {
	rows := make([]domain.Row, 20)
	for i := 0; i < 20; i++ {
		rows[i] = domain.Row{"val": string(rune('0' + i%10))}
	}
	ds := makeDS("test", []domain.Column{col("val", 0, 10)}, rows)
	p := profiler.Profile(ds)
	cp := p.ColumnProfiles[0]
	if len(cp.Distribution) == 0 {
		t.Fatal("expected distribution bins for numeric column")
	}
}

func TestProfile_TopValues(t *testing.T) {
	rows := []domain.Row{
		{"status": "A"}, {"status": "A"}, {"status": "A"},
		{"status": "B"}, {"status": "B"},
		{"status": "C"},
	}
	ds := makeDS("test", []domain.Column{col("status", 0, 3)}, rows)
	p := profiler.Profile(ds)
	cp := p.ColumnProfiles[0]
	if len(cp.TopValues) == 0 {
		t.Fatal("expected top values")
	}
	if cp.TopValues[0].Value != "A" {
		t.Fatalf("top value = %q, want A", cp.TopValues[0].Value)
	}
	if cp.TopValues[0].Count != 3 {
		t.Fatalf("top value count = %d, want 3", cp.TopValues[0].Count)
	}
}
