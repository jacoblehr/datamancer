package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReconciliationSample(t *testing.T) {
	fixtures := filepath.Join("..", "..", "examples", "sample-reconciliation")
	dir := t.TempDir()
	out := filepath.Join(dir, "result.csv")
	const header = "transaction_id,statement_minor,ledger_minor,status\n"
	const jan = header + "TX-A,-1250,-1250,matched\nTX-B,200,,missing_in_ledger\nTX-C,450,400,amount_mismatch\n"
	const feb = header + "TX-C,400,400,matched\nTX-D,500,,missing_in_ledger\n"
	for _, tc := range []struct {
		input string
		code  int
		want  string
	}{
		{"statement-2025-01.csv", 0, jan},
		{"statement-2025-02.csv", 0, feb},
		{"statement-duplicate.csv", 3, feb},
	} {
		args := []string{"--recipe", filepath.Join(fixtures, "reconciliation.recipe.yaml"), "--input", filepath.Join(fixtures, tc.input),
			"--input", "ledger=" + filepath.Join(fixtures, "ledger.csv"), "--out", out, "--data-dir", filepath.Join(dir, "data")}
		if code := runCommand(args); code != tc.code {
			t.Fatalf("%s: exit %d, want %d", tc.input, code, tc.code)
		}
		if got, err := os.ReadFile(out); err != nil || string(got) != tc.want {
			t.Fatalf("%s: output %q, want %q (error %v)", tc.input, got, tc.want, err)
		}
	}
}
