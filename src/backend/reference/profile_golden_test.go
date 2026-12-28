package reference

import (
	"encoding/json"
	"maps"
	"math"
	"os"
	"slices"
	"testing"

	"datamancer/src/backend/domain"
)

// summaryFixture mixes numbers, dates, booleans, emails, URLs, whitespace,
// case variants, blanks and nulls so every counter in summarizeColumn moves.
func summaryFixture() *domain.RowSet {
	values := []any{"1", "2", "3", "400", " 5 ", "3.5", "-2", "abc", "ABC", "Abc", "", nil, "true", "no", "2024-01-02",
		"2024-01-02T10:11:12Z", "01/02/2024", "02-01-2024", "a@b.com", "bad@", "https://x.org", "http://y", "1e3", "1,000", "ß", "日本語"}
	ds := &domain.RowSet{Columns: []domain.Column{{Name: "v"}, {Name: "w"}}}
	for i, v := range values {
		ds.Rows = append(ds.Rows, domain.Row{"v": v, "w": float64(i * i % 17)})
	}
	return ds
}

// TestSummarizeGolden pins Summarize's full output. Regenerate deliberately
// with DATAMANCER_UPDATE_GOLDEN=1 after an intended change.
func TestSummarizeGolden(t *testing.T) {
	got, err := json.MarshalIndent(Summarize(summaryFixture()), "", " ")
	if err != nil {
		t.Fatal(err)
	}
	const path = "testdata/summarize.golden.json"
	if os.Getenv("DATAMANCER_UPDATE_GOLDEN") != "" {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var gotValue, wantValue any
	if err := json.Unmarshal(got, &gotValue); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(want, &wantValue); err != nil {
		t.Fatal(err)
	}
	if !sameJSON(gotValue, wantValue) {
		t.Fatalf("Summarize output changed; diff the output against %s", path)
	}
}

// sameJSON compares decoded JSON, allowing numbers to differ in their last
// bits: arm64 fuses a multiply and add that amd64 rounds separately.
func sameJSON(a, b any) bool {
	switch a := a.(type) {
	case float64:
		b, ok := b.(float64)
		return ok && math.Abs(a-b) <= 1e-12*math.Max(1, math.Abs(b))
	case []any:
		b, ok := b.([]any)
		return ok && slices.EqualFunc(a, b, sameJSON)
	case map[string]any:
		b, ok := b.(map[string]any)
		return ok && maps.EqualFunc(a, b, sameJSON)
	default:
		return a == b
	}
}
