package main

import (
	"os"
	"path/filepath"
	"strings"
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

func TestRecipeTestCommandCatchesChangedRecipe(t *testing.T) {
	sample := filepath.Join("..", "..", "examples", "sample-reconciliation")
	recipe := filepath.Join(sample, "reconciliation.recipe.yaml")
	cases := filepath.Join(sample, "cases")
	if code := dispatch([]string{"test", "--recipe", recipe, "--cases", cases}); code != exitOK {
		t.Fatalf("sample cases: exit %d", code)
	}
	text, err := os.ReadFile(recipe)
	if err != nil {
		t.Fatal(err)
	}
	changed := filepath.Join(t.TempDir(), "changed.yaml")
	if err := os.WriteFile(changed, []byte(strings.ReplaceAll(string(text), `'amount_mismatch'`, `'differs'`)), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := dispatch([]string{"test", "--recipe", changed, "--cases", cases}); code != exitFailed {
		t.Fatalf("changed recipe: exit %d, want %d", code, exitFailed)
	}
	if got := lineDiff("a\nb\n", "a\nc\n"); got != "  + c\n  - b" && got != "  - b\n  + c" {
		t.Fatalf("diff %q", got)
	}
}
