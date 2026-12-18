package automation

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestListFindsMatchingFilesOldestFirst(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	write := func(name string, age time.Duration) {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, now.Add(-age), now.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	write("jan.csv", time.Hour)
	write("feb.CSV", 30*time.Minute)
	write("notes.txt", time.Hour)
	write(".hidden.csv", time.Hour)
	if err := os.Mkdir(filepath.Join(dir, "sub.csv"), 0o700); err != nil {
		t.Fatal(err)
	}

	files, err := List(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || filepath.Base(files[0].Path) != "jan.csv" || filepath.Base(files[1].Path) != "feb.CSV" {
		t.Fatalf("files = %+v", files)
	}
	// Replacing a file gives it a new version key.
	before := files[0].Key
	write("jan.csv", 10*time.Minute)
	if files, _ = List(dir, "*.csv"); len(files) != 2 || filepath.Base(files[1].Path) != "jan.csv" || files[1].Key == before {
		t.Fatalf("after replacing jan: %+v", files)
	}
	if ok, _ := MatchPattern("orders-*.{csv,xlsx}", "Orders-2025.XLSX"); !ok {
		t.Error("alternation should match case-insensitively")
	}
	if _, err := MatchPattern("{csv", "a"); err == nil {
		t.Error("unclosed { accepted")
	}
}
