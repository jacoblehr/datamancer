package samples

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// Each embedded pack must match examples/<pack>, which is what the docs and
// the headless walkthroughs use.
func TestPacksMatchExamples(t *testing.T) {
	if names, _ := Orders.DataFiles(); len(names) != 5 {
		t.Fatalf("orders data files: %v", names)
	}
	for _, pack := range All {
		names, err := pack.DataFiles()
		if err != nil || len(names) == 0 {
			t.Fatalf("%s data files: %v %v", pack.ID, names, err)
		}
		for _, recipe := range pack.Recipes {
			names = append(names, recipe.File)
		}
		for _, name := range names {
			embedded, err := pack.Read(name)
			if err != nil {
				t.Fatal(err)
			}
			onDisk, err := os.ReadFile(filepath.Join("..", "..", "..", "examples", pack.ExampleDir, name))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(embedded, onDisk) {
				t.Errorf("%s differs from examples/%s; copy it into src/backend/samples/%s", name, pack.ExampleDir, pack.Dir)
			}
		}
		for _, recipe := range pack.Recipes {
			for input, file := range recipe.Inputs {
				if _, err := pack.Read(file); err != nil {
					t.Errorf("%s recipe %s input %q: %v", pack.ID, recipe.File, input, err)
				}
			}
		}
		if got, ok := Lookup(pack.ID); !ok || got.Dir != pack.Dir {
			t.Errorf("Lookup(%q) = %+v, %v", pack.ID, got, ok)
		}
	}
}
