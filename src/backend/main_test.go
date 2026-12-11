package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"refinery/src/backend/domain"
	"refinery/src/backend/server"
	"refinery/src/backend/store"
)

func TestRunCommandFailOnDriftPreservesExportAndBaseline(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	out := filepath.Join(dir, "out.csv")
	write := func(name, text string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	recipe := write("recipe.yaml", `version: workflow.v2
name: Monthly drift gate
inputs:
  - id: main
    columns:
      - {name: name, type: string, required: true}
steps:
  - {id: trim, type: transform, column: name, op: trim}
`)
	first := write("first.csv", "name\n Ada \n")
	changed := write("changed.csv", "name\n Bob \n Carol \n Dave \n")
	run := func(input string, strict bool, want int) {
		t.Helper()
		args := []string{"--recipe", recipe, "--input", input, "--out", out, "--data-dir", dataDir}
		if strict {
			args = append(args, "--fail-on-drift")
		}
		if got := runCommand(args); got != want {
			t.Fatalf("exit code = %d, want %d", got, want)
		}
	}
	readOutput := func() []byte {
		t.Helper()
		got, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	run(first, true, 0)
	baseline := readOutput()
	for range 2 {
		run(changed, true, 3)
		if got := readOutput(); !bytes.Equal(got, baseline) {
			t.Fatalf("drift replaced the export: got %q, want %q", got, baseline)
		}
	}

	st, err := store.Open(filepath.Join(dataDir, "refinery.db"))
	if err != nil {
		t.Fatal(err)
	}
	runs, err := st.ListRuns(server.RecipeWorkflowID("Monthly drift gate"))
	_ = st.Close()
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 3 || runs[2].Status != domain.RunStatusSucceeded {
		t.Fatalf("expected two rejected runs and a successful baseline, got %+v", runs)
	}
	for _, rejected := range runs[:2] {
		if rejected.Status != domain.RunStatusFailed || rejected.PreviousRunID != runs[2].ID || len(rejected.Drift) == 0 || len(rejected.Artifacts) != 0 || len(rejected.StepDatasetIDs) != 0 {
			t.Fatalf("rejection was not recorded before execution against the original baseline: %+v", rejected)
		}
	}

	// Warning-only mode still publishes, and the newly accepted run becomes the baseline.
	run(changed, false, 0)
	if got := readOutput(); string(got) != "name\nBob\nCarol\nDave\n" {
		t.Fatalf("warning-only run did not publish: %q", got)
	}
	run(changed, true, 0)
}

func TestRunCommandRejectsReferenceOnlyDrift(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	recipe := write("recipe.yaml", `version: workflow.v2
name: Monthly orders
inputs: [{id: orders}, {id: prices}]
steps:
  - {id: join, type: transform, op: join, params: {input: prices, on: [sku], how: left}}
`)
	orders := write("orders.csv", "sku,qty\nA,1\n")
	jan := write("jan.csv", "sku,price\nA,10\n")
	feb := write("feb.csv", "sku,price\nA,11\nB,20\nC,30\n")
	out := filepath.Join(dir, "out.csv")
	run := func(prices string, want int) {
		t.Helper()
		if got := runCommand([]string{"--recipe", recipe, "--input", orders, "--input", "prices=" + prices, "--out", out, "--data-dir", filepath.Join(dir, "data"), "--fail-on-drift"}); got != want {
			t.Fatalf("exit code = %d, want %d", got, want)
		}
	}
	run(jan, 0)
	run(feb, 3)
	if got, err := os.ReadFile(out); err != nil || string(got) != "sku,qty,price\nA,1,10\n" {
		t.Fatalf("reference drift replaced the accepted export: %q, %v", got, err)
	}
}

// A failed check step exits 3 and leaves the previous export untouched.
func TestRunCommandFailedCheckExits3(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	recipe := write("recipe.yaml", `version: workflow.v2
name: Checked orders
steps:
  - {id: unique-ids, type: transform, op: assert, params: {check: unique, columns: [id]}}
`)
	out := filepath.Join(dir, "out.csv")
	args := func(input string) []string {
		return []string{"--recipe", recipe, "--input", input, "--out", out, "--data-dir", filepath.Join(dir, "data")}
	}
	if code := runCommand(args(write("good.csv", "id\n1\n2\n"))); code != 0 {
		t.Fatalf("good input: exit %d", code)
	}
	if code := runCommand(args(write("dupes.csv", "id\n1\n1\n"))); code != 3 {
		t.Fatalf("duplicate ids: exit %d, want 3", code)
	}
	if got, err := os.ReadFile(out); err != nil || string(got) != "id\n1\n2\n" {
		t.Fatalf("failed check replaced the export: %q %v", got, err)
	}
}
