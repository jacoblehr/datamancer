package automation

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseCronAndNext(t *testing.T) {
	loc := time.UTC
	base := time.Date(2025, 3, 14, 10, 7, 30, 0, loc) // Friday
	cases := []struct {
		expr string
		want time.Time
	}{
		{"*/15 * * * *", time.Date(2025, 3, 14, 10, 15, 0, 0, loc)},
		{"0 6 * * *", time.Date(2025, 3, 15, 6, 0, 0, 0, loc)},
		{"30 8 * * mon-fri", time.Date(2025, 3, 17, 8, 30, 0, 0, loc)},
		{"0 0 1 * *", time.Date(2025, 4, 1, 0, 0, 0, 0, loc)},
		{"@hourly", time.Date(2025, 3, 14, 11, 0, 0, 0, loc)},
		{"0 9 * * 7", time.Date(2025, 3, 16, 9, 0, 0, 0, loc)},
		{"0 12 1 jan *", time.Date(2026, 1, 1, 12, 0, 0, 0, loc)},
		// Both day fields restricted: either matches (the 20th, or Mondays).
		{"0 0 20 * 1", time.Date(2025, 3, 17, 0, 0, 0, 0, loc)},
	}
	for _, c := range cases {
		s, err := ParseCron(c.expr)
		if err != nil {
			t.Fatalf("%s: %v", c.expr, err)
		}
		if got := s.Next(base); !got.Equal(c.want) {
			t.Errorf("%s: next = %v, want %v", c.expr, got, c.want)
		}
	}
	for _, bad := range []string{"", "* * * *", "60 * * * *", "* 24 * * *", "*/0 * * * *", "a * * * *", "5-1 * * * *"} {
		if _, err := ParseCron(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if s, _ := ParseCron("0 0 31 2 *"); !s.Next(base).IsZero() {
		t.Error("impossible schedule should have no next time")
	}
}

func TestScanFindsNewSettledFiles(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	write := func(name string, age time.Duration) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, now.Add(-age), now.Add(-age)); err != nil {
			t.Fatal(err)
		}
		return path
	}
	old := write("jan.csv", time.Hour)
	write("feb.CSV", 30*time.Minute)
	write("notes.txt", time.Hour)
	write("partial.csv", 0)
	if err := os.Mkdir(filepath.Join(dir, "sub.csv"), 0o700); err != nil {
		t.Fatal(err)
	}

	files, err := Scan(dir, "", nil, 5*time.Second, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || filepath.Base(files[0].Path) != "jan.csv" || filepath.Base(files[1].Path) != "feb.CSV" {
		t.Fatalf("files = %+v", files)
	}
	processed := map[string]string{old: files[0].Key}
	if files, _ = Scan(dir, "*.csv", processed, 5*time.Second, now); len(files) != 1 {
		t.Fatalf("after processing jan: %+v", files)
	}
	// Replacing a processed file makes it new again.
	write("jan.csv", 10*time.Minute)
	if files, _ = Scan(dir, "*.csv", processed, 5*time.Second, now); len(files) != 2 {
		t.Fatalf("after replacing jan: %+v", files)
	}
	if ok, _ := MatchPattern("orders-*.{csv,xlsx}", "Orders-2025.XLSX"); !ok {
		t.Error("alternation should match case-insensitively")
	}
	if _, err := MatchPattern("{csv", "a"); err == nil {
		t.Error("unclosed { accepted")
	}
}
