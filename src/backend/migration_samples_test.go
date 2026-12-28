package main

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// The migration samples must keep finding exactly what their READMEs list.
func TestMigrationSamples(t *testing.T) {
	for _, tc := range []struct {
		dir, recipe, legacy, migrated string
		want                          []string
	}{
		{"sample-invoice-migration", "invoices.recipe.yaml", "legacy-invoices.csv", "migrated-invoices.csv", []string{
			`missing ["AU01","1106"]`,
			`missing ["NZ01","1021"]`,
			`unexpected ["AU01","9001"]`,
			`value_discrepancy ["AU01","1094"] customer_id different`,
			`value_discrepancy ["NZ01","1029"] invoice_date different`,
			`value_discrepancy ["NZ01","1052"] amount different`,
		}},
		{"sample-balance-migration", "balances.recipe.yaml", "legacy-balances.csv", "migrated-balances.csv", []string{
			`duplicate_key ["GL-5000"]`,
			`missing ["GL-5000"]`,
			`missing ["GL-6000"]`,
			`value_discrepancy ["GL-1100"] balance tolerated`,
			`value_discrepancy ["GL-2100"] balance different`,
			`value_discrepancy ["GL-4000"] balance tolerated`,
		}},
	} {
		t.Run(tc.dir, func(t *testing.T) {
			fixtures := filepath.Join("..", "..", "examples", tc.dir)
			dir := t.TempDir()
			out := filepath.Join(dir, "findings.csv")
			args := func(recipe, data string) []string {
				return []string{"--recipe", recipe, "--input", filepath.Join(fixtures, tc.legacy),
					"--input", "migrated=" + filepath.Join(fixtures, tc.migrated), "--data-dir", filepath.Join(dir, data), "--out", out}
			}
			recipe := filepath.Join(fixtures, tc.recipe)
			if code := runCommand(args(recipe, "gated")); code != exitDrift {
				t.Fatalf("exit %d, want %d", code, exitDrift)
			}
			// Make the findings advisory to read them back.
			text, err := os.ReadFile(recipe)
			if err != nil {
				t.Fatal(err)
			}
			advisory := filepath.Join(dir, "advisory.recipe.yaml")
			if err := os.WriteFile(advisory, append(text, "      fail_on: []\n"...), 0o600); err != nil {
				t.Fatal(err)
			}
			if code := runCommand(args(advisory, "advisory")); code != exitOK {
				t.Fatalf("advisory exit %d", code)
			}
			file, err := os.Open(out)
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			rows, err := csv.NewReader(file).ReadAll()
			if err != nil {
				t.Fatal(err)
			}
			col := func(row []string, name string) string { return row[slices.Index(rows[0], name)] }
			var got []string
			for _, row := range rows[1:] {
				key := col(row, "expected_raw_key")
				if key == "" || key == "[null]" || key == "[null,null]" {
					key = col(row, "actual_raw_key")
				}
				finding := col(row, "category") + " " + key
				if field := col(row, "field"); field != "" {
					finding += " " + field + " " + col(row, "field_result")
				}
				got = append(got, finding)
			}
			slices.Sort(got)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("findings:\n%q\nwant:\n%q", got, tc.want)
			}
		})
	}
}
