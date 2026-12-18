package transform

import (
	"testing"
	"time"
)

func TestTextPrintsDatesOneWay(t *testing.T) {
	for _, tc := range []struct {
		value any
		want  string
	}{
		{time.Date(2025, 1, 19, 0, 0, 0, 0, time.UTC), "2025-01-19"},
		{time.Date(2025, 1, 19, 10, 30, 0, 0, time.UTC), "2025-01-19T10:30:00Z"},
		{time.Date(2025, 1, 19, 0, 0, 0, 500_000_000, time.UTC), "2025-01-19T00:00:00.5Z"},
		{time.Date(2025, 1, 19, 0, 0, 0, 0, time.FixedZone("AEST", 10*3600)), "2025-01-19T00:00:00+10:00"},
		{1.5, "1.5"},
		{"text", "text"},
	} {
		if got := Text(tc.value); got != tc.want {
			t.Errorf("Text(%v) = %q, want %q", tc.value, got, tc.want)
		}
	}
}
