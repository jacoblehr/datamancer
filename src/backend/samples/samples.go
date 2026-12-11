// Package samples embeds the sample data packs the desktop app can install
// as a ready-made project. The files are copies of examples/<pack>; a test
// keeps them identical.
package samples

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

//go:embed orders
var files embed.FS

// Pack describes a sample project: its data files, its workflow recipes and
// which file each recipe input starts with.
type Pack struct {
	ID          string
	ProjectName string
	Dir         string // directory inside the embedded FS (and under examples/)
	Recipes     []Recipe
}

// Recipe is one workflow in a pack, with the data files initially selected
// for its inputs (input ID → file name; the primary input is "").
type Recipe struct {
	File   string
	Inputs map[string]string
}

// Orders is the monthly-orders pack (examples/sample-orders).
var Orders = Pack{
	ID:          "orders",
	ProjectName: "Sample: monthly orders",
	Dir:         "orders",
	Recipes: []Recipe{{
		File:   "monthly-orders.recipe.yaml",
		Inputs: map[string]string{"": "orders-2025-01.csv", "prices": "price-list.csv"},
	}},
}

// Lookup returns a pack by ID.
func Lookup(id string) (Pack, bool) {
	if id == Orders.ID {
		return Orders, true
	}
	return Pack{}, false
}

// DataFiles lists the pack's data files (everything except recipes), sorted.
func (p Pack) DataFiles() ([]string, error) {
	entries, err := fs.ReadDir(files, p.Dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && !strings.HasSuffix(e.Name(), ".recipe.yaml") {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

// Read returns one embedded file of the pack.
func (p Pack) Read(name string) ([]byte, error) {
	return files.ReadFile(p.Dir + "/" + name)
}

// Extract writes the pack's data files into dir (created if needed) so they
// can be imported and later re-selected from a file dialog. Existing files
// are overwritten with the pristine copies.
func (p Pack) Extract(dir string) error {
	names, err := p.DataFiles()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, name := range names {
		data, err := p.Read(name)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return fmt.Errorf("write sample %s: %w", name, err)
		}
	}
	return nil
}
