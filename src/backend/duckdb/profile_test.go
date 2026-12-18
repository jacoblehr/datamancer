package duckdb

import (
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"testing"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/reference"
)

// TestSnapshotProfileAgreesWithGo checks that SQL summaries over a snapshot
// produce the same profile as the Go summarizer over the same rows. Means and
// standard deviations may differ in the last bits (DuckDB sums in parallel).
func TestSnapshotProfileAgreesWithGo(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	if err := s.ExecSQL(ctx, `CREATE TABLE input (
		name VARCHAR, email VARCHAR, status VARCHAR, amount VARCHAR, mixed VARCHAR, day VARCHAR,
		n BIGINT, f DOUBLE, d DECIMAL(10,2), dt DATE, flag BOOLEAN, empty VARCHAR)`); err != nil {
		t.Fatal(err)
	}
	names := []any{" Alice", "Bob ", "Carol", "\u00a0Dan", "Eve", nil, "Frank", "ß straße", "", "   "}
	emails := []any{"a@example.com", "bad-email", "c@example.org", nil, "d@x.io", "e@y.co", "nope", "f@z.net", "g@h.ij", "k@l.mn"}
	statuses := []any{"Active", "active", "ACTIVE", "inactive", "Inactive", "active", "active", "pending", "active", "active"}
	amounts := []any{"10", "20.5", "-3", "1e3", "abc", "1,000", "0x10", "NaN", "100000", "7"}
	mixed := []any{"1", "2024-01-02", "true", "word", "3.5", "01/02/2024", "02-01-2024", "no", "4", "x"}
	days := []any{"2024-01-02", "2024-03-15", "2024-02-30", "2024-01-02T10:00:00Z", "2023-12-31", "not a date", "2024-06-01", nil, "2025-01-01", "2024-01-02"}
	for i := range 120 {
		j := i % 10
		f := fmt.Sprintf("%g", float64(i*i)/7)
		if i == 119 {
			f = "1e6" // an outlier
		}
		q := fmt.Sprintf("INSERT INTO input VALUES (?, ?, ?, ?, ?, ?, %d, %s, %d.%02d, DATE '2024-01-01' + %d, %t, NULL)",
			i*13-200, f, i, i%100, i*11, i%3 == 0)
		if _, err := s.DB().ExecContext(ctx, q, names[j], emails[j], statuses[j], amounts[j], mixed[j], days[j]); err != nil {
			t.Fatal(err)
		}
	}
	// Exact duplicate rows.
	if err := s.ExecSQL(ctx, "INSERT INTO input SELECT * FROM input LIMIT 3"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "profile.parquet")
	if err := s.SnapshotParquet(ctx, "input", path); err != nil {
		t.Fatal(err)
	}
	if err := s.OpenParquetView(ctx, path, "snapshot"); err != nil {
		t.Fatal(err)
	}
	ds, err := s.LoadRows(ctx, "snapshot", 0)
	if err != nil {
		t.Fatal(err)
	}
	if ds.Columns, err = s.DescribeTable(ctx, "snapshot"); err != nil {
		t.Fatal(err)
	}
	ds.ID = "ds"
	got, err := s.ProfileSnapshot(ctx, "ds", path, ds.Columns)
	if err != nil {
		t.Fatal(err)
	}
	want := reference.Profile(ds)
	if got.DuplicateRows != 3 {
		t.Errorf("duplicates = %d, want 3", got.DuplicateRows)
	}
	compareJSON(t, "profile", toJSON(t, got), toJSON(t, want))

	// A DATE column profiles as a date, with its values in YYYY-MM-DD form.
	for _, column := range got.ColumnProfiles {
		if column.Name != "dt" {
			continue
		}
		if column.InferredType != domain.ColumnTypeDate {
			t.Errorf("dt inferred as %s, want date", column.InferredType)
		}
		for _, top := range column.TopValues {
			if len(top.Value) != len("2024-01-01") {
				t.Errorf("dt top value %q is not YYYY-MM-DD", top.Value)
			}
		}
	}

	// The fixture exercises every issue type.
	seen := map[domain.IssueType]bool{}
	for _, issue := range got.Issues {
		seen[issue.Type] = true
	}
	for _, typ := range []domain.IssueType{domain.IssueTypeInvalidEmail, domain.IssueTypeMixedDateFormats,
		domain.IssueTypeInconsistentEnum, domain.IssueTypeHighNullRate, domain.IssueTypeDuplicateRows,
		domain.IssueTypeLeadingTrailing, domain.IssueTypeMixedTypes, domain.IssueTypeSuspiciousOutlier} {
		if !seen[typ] {
			t.Errorf("fixture produced no %s issue", typ)
		}
	}
}

func toJSON(t *testing.T, v any) any {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func compareJSON(t *testing.T, path string, got, want any) {
	t.Helper()
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok || len(g) != len(w) {
			t.Errorf("%s: SQL %v, Go %v", path, got, want)
			return
		}
		for k := range w {
			compareJSON(t, path+"."+k, g[k], w[k])
		}
	case []any:
		g, ok := got.([]any)
		if !ok || len(g) != len(w) {
			t.Errorf("%s: SQL %v, Go %v", path, got, want)
			return
		}
		for i := range w {
			compareJSON(t, fmt.Sprintf("%s[%d]", path, i), g[i], w[i])
		}
	case float64:
		g, ok := got.(float64)
		if !ok || math.Abs(g-w) > 1e-9*math.Max(1, math.Abs(w)) {
			t.Errorf("%s: SQL %v, Go %v", path, got, want)
		}
	default:
		if got != want {
			t.Errorf("%s: SQL %v, Go %v", path, got, want)
		}
	}
}
