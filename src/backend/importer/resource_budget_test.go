package importer

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFallbackCSVImportIsBounded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "many.csv")
	if err := os.WriteFile(path, []byte("name\n"+strings.Repeat("hello\n", RowLimit+1)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Import(path); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("expected bounded fallback import, got %v", err)
	}
}

func TestImportByteCellAndColumnBudgets(t *testing.T) {
	for _, budget := range []rowBudget{{rows: RowLimit}, {cells: CellLimit}, {bytes: ValueByteLimit}} {
		if err := budget.add(map[string]any{"name": "value"}); !errors.Is(err, ErrResourceLimit) {
			t.Fatalf("budget not enforced: %+v: %v", budget, err)
		}
	}
	path := filepath.Join(t.TempDir(), "wide.csv")
	if err := os.WriteFile(path, []byte(strings.Repeat("name,", ColumnLimit)+"last\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Import(path); !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("header-only column limit: %v", err)
	}
}
