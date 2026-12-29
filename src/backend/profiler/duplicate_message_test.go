package profiler

import "testing"

// Method: a table over member and extra-copy counts, covering the singular
// forms, which apply to a count of one, and the plural forms otherwise.
func TestDuplicateMessageWording(t *testing.T) {
	cases := []struct {
		members, extra int64
		want           string
	}{
		{2, 1, "2 rows are exact duplicates of another row (1 extra copy)"},
		{3, 2, "3 rows are exact duplicates of another row (2 extra copies)"},
		{1, 1, "1 row is an exact duplicate of another row (1 extra copy)"},
	}
	for _, c := range cases {
		if got := duplicateMessage(c.members, c.extra); got != c.want {
			t.Errorf("duplicateMessage(%d, %d) = %q, want %q", c.members, c.extra, got, c.want)
		}
	}
}
