package transform

import (
	"math"
	"testing"
)

func TestSliceBoundsStayWithinRows(t *testing.T) {
	for name, tc := range map[string]struct {
		params     map[string]any
		start, end int64
	}{
		"defaults":          {map[string]any{}, 0, 10},
		"count overflows":   {map[string]any{"start": 3, "count": int64(math.MaxInt64)}, 3, 10},
		"huge start":        {map[string]any{"start": int64(math.MaxInt64)}, 10, 10},
		"negative start":    {map[string]any{"start": -5, "end": 2}, 0, 2},
		"end before start":  {map[string]any{"start": 6, "end": 2}, 6, 6},
		"string parameters": {map[string]any{"start": "2", "count": "3"}, 2, 5},
	} {
		if start, end := SliceBounds(tc.params, 10); start != tc.start || end != tc.end {
			t.Errorf("%s: got [%d,%d), want [%d,%d)", name, start, end, tc.start, tc.end)
		}
	}
}

func TestSplitIndexBeyondPlatformIntIsNull(t *testing.T) {
	if got := splitValue("a,b", map[string]any{"index": "9223372036854775807"}); got != nil {
		t.Fatalf("got %v", got)
	}
	if got := splitValue("a, b", map[string]any{"index": 1}); got != "b" {
		t.Fatalf("got %v", got)
	}
}
