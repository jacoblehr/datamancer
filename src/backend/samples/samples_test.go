package samples

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// The embedded pack must match examples/sample-orders, which is what the docs
// and the headless walkthrough use.
func TestOrdersPackMatchesExamples(t *testing.T) {
	names, err := Orders.DataFiles()
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 5 {
		t.Fatalf("data files: %v", names)
	}
	for _, name := range append(names, Orders.Recipes[0].File) {
		embedded, err := Orders.Read(name)
		if err != nil {
			t.Fatal(err)
		}
		onDisk, err := os.ReadFile(filepath.Join("..", "..", "..", "examples", "sample-orders", name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(embedded, onDisk) {
			t.Errorf("%s differs from examples/sample-orders; copy it into src/backend/samples/orders", name)
		}
	}
	for _, recipe := range Orders.Recipes {
		for input, file := range recipe.Inputs {
			if _, err := Orders.Read(file); err != nil {
				t.Errorf("recipe %s input %q: %v", recipe.File, input, err)
			}
		}
	}
}
