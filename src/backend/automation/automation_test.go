package automation

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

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
