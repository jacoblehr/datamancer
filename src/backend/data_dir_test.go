package main

import (
	"os"
	"testing"
)

// A relative --data-dir once stored snapshot paths that already held the
// directory, so reading them back doubled it ("d/d/datasets/...").
func TestRunRelativeDataDir(t *testing.T) {
	t.Chdir(t.TempDir())
	recipe := "version: workflow.v1\nname: Relative\nsteps:\n  - {id: trim, type: transform, column: name, op: trim}\n"
	if err := os.WriteFile("recipe.yaml", []byte(recipe), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("in.csv", []byte("name\n Ada \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The second run reads what the first one stored.
	for i := range 2 {
		if code := runCommand([]string{"--recipe", "recipe.yaml", "--input", "in.csv", "--out", "out.csv", "--data-dir", "d"}); code != exitOK {
			t.Fatalf("run %d: exit %d, want %d", i+1, code, exitOK)
		}
	}
}
