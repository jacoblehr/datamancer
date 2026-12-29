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

//go:embed orders contacts inventory reconciliation support compare/* invoices balances customers
var files embed.FS

// Pack describes a sample project: its data files, its workflow recipes and
// which file each recipe input starts with.
type Pack struct {
	ID          string `json:"id"`
	ProjectName string `json:"projectName"`
	// Summary says what the pack teaches, for the sample gallery.
	Summary string `json:"summary"`
	// Dir is the directory inside the embedded FS; examples/<ExampleDir> holds
	// the same files.
	Dir        string   `json:"-"`
	ExampleDir string   `json:"-"`
	Recipes    []Recipe `json:"-"`
}

// Recipe is one workflow in a pack, with the data files initially selected
// for its inputs (input ID → file name; the primary input is "").
type Recipe struct {
	File   string
	Inputs map[string]string
}

// Invoices is the primary migration sample: composite keys, with codes and
// dates reformatted by the new system.
var Invoices = Pack{
	ID:          "invoices",
	ProjectName: "Sample: invoice migration",
	Summary:     "Verify migrated invoices whose company codes, numbers, customer codes and dates were reformatted.",
	Dir:         "invoices",
	ExampleDir:  "sample-invoice-migration",
	Recipes: []Recipe{{
		File:   "invoices.recipe.yaml",
		Inputs: map[string]string{"": "legacy-invoices.csv", "migrated": "migrated-invoices.csv"},
	}},
}

// Balances is the balance migration sample: tolerance and duplicate keys.
var Balances = Pack{
	ID:          "balances",
	ProjectName: "Sample: balance migration",
	Summary:     "Verify migrated account balances within a rounding tolerance and catch duplicated accounts.",
	Dir:         "balances",
	ExampleDir:  "sample-balance-migration",
	Recipes: []Recipe{{
		File:   "balances.recipe.yaml",
		Inputs: map[string]string{"": "legacy-balances.csv", "migrated": "migrated-balances.csv"},
	}},
}

// Orders is the monthly-orders pack (examples/sample-orders).
var Orders = Pack{
	ID:          "orders",
	ProjectName: "Sample: monthly orders",
	Summary:     "Clean a monthly orders export, join a price list, and see drift and renamed columns next month.",
	Dir:         "orders",
	ExampleDir:  "sample-orders",
	Recipes: []Recipe{{
		File:   "monthly-orders.recipe.yaml",
		Inputs: map[string]string{"": "orders-2025-01.csv", "prices": "price-list.csv"},
	}},
}

// Contacts is the contact-list dedupe pack (examples/sample-contacts).
var Contacts = Pack{
	ID:          "contacts",
	ProjectName: "Sample: contact list cleanup",
	Summary:     "Tidy names, emails and countries in a CRM export and keep one row per person.",
	Dir:         "contacts",
	ExampleDir:  "sample-contacts",
	Recipes: []Recipe{{
		File:   "contacts.recipe.yaml",
		Inputs: map[string]string{"": "contacts-2025-q1.csv"},
	}},
}

// Inventory is the stock + supplier reorder pack (examples/sample-inventory).
var Inventory = Pack{
	ID:          "inventory",
	ProjectName: "Sample: reorder report",
	Summary:     "Find stock below its reorder point, join suppliers, and stop the run when a supplier is missing.",
	Dir:         "inventory",
	ExampleDir:  "sample-inventory",
	Recipes: []Recipe{{
		File:   "reorder.recipe.yaml",
		Inputs: map[string]string{"": "stock-2025-05.csv", "suppliers": "suppliers.csv"},
	}},
}

// Reconciliation is the synthetic bank statement + ledger pack.
var Reconciliation = Pack{
	ID:          "reconciliation",
	ProjectName: "Sample: statement reconciliation",
	Summary:     "Compare a bank statement with a ledger by exact transaction ID, then rerun on next month's statement.",
	Dir:         "reconciliation",
	ExampleDir:  "sample-reconciliation",
	Recipes: []Recipe{{
		File:   "reconciliation.recipe.yaml",
		Inputs: map[string]string{"": "statement-2025-01.csv", "ledger": "ledger.csv"},
	}},
}

// Support combines weekly email CSV and chat JSON exports.
var Support = Pack{
	ID:          "support",
	ProjectName: "Sample: support response triage",
	Summary:     "Append email CSV and chat JSON, flag late replies and missing times, then rerun with next week's exports.",
	Dir:         "support",
	ExampleDir:  "sample-support",
	Recipes: []Recipe{{
		File:   "triage.recipe.yaml",
		Inputs: map[string]string{"": "email-week-1.csv", "chat": "chat-week-1.json"},
	}},
}

// Compare is the migration rehearsal shared by desktop and CLI onboarding.
var Compare = Pack{
	ID:          "compare",
	ProjectName: "Sample: migration rehearsal",
	Summary:     "Verify two customer exports and investigate the blockers before cutover.",
	Dir:         "compare",
	ExampleDir:  "sample-compare",
	Recipes: []Recipe{{
		File:   "customers.recipe.yaml",
		Inputs: map[string]string{"": "legacy-customers.csv", "replacement": "replacement-customers.csv"},
	}},
}

// Customers is a single recurring export to explore and profile. It has no
// recipe: opening it creates no workflow.
var Customers = Pack{
	ID:          "customers",
	ProjectName: "Sample: customer export",
	Summary:     "Explore a customer export",
	Dir:         "customers",
	ExampleDir:  "sample-customer-export",
}

// All lists the packs in gallery order: migration samples first. The desktop
// app leads with "customers" and offers "invoices" as a link.
var All = []Pack{Invoices, Balances, Compare, Orders, Contacts, Inventory, Reconciliation, Support, Customers}

// Lookup returns a pack by ID.
func Lookup(id string) (Pack, bool) {
	for _, p := range All {
		if p.ID == id {
			return p, true
		}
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
