package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/server"
	"datamancer/src/backend/store"
)

func TestRunExitCodeFindingGate(t *testing.T) {
	if got := runExitCode(&server.FindingGateError{RunID: "run-1", Triggers: []domain.CompareGateTrigger{{StepID: "compare", Category: "missing", Count: 1}}}); got != exitDrift {
		t.Fatalf("finding gate exit code = %d, want %d", got, exitDrift)
	}
}

func TestRunCommandCompareGateRedactsFindingsAndDoesNotCreateReport(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	recipe := write("compare.yaml", `version: workflow.v1
name: CLI findings gate
inputs:
  - id: expected
  - id: actual
steps:
  - id: compare
    op: compare
    params:
      input: actual
      keys: [{expected: id, actual: id}]
      fields: [{expected: value, actual: value}]
`)
	expected := write("expected.csv", "id,value\n1,SECRET_EXPECTED\n")
	actual := write("actual.csv", "id,value\n1,SECRET_ACTUAL\n")
	dataDir := filepath.Join(dir, "data")
	out := filepath.Join(dir, "output.csv")
	reader, stderr, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = stderr
	code := runCommand([]string{"--recipe", recipe, "--input", "expected=" + expected, "--input", "actual=" + actual, "--out", out, "--data-dir", dataDir})
	_ = stderr.Close()
	os.Stderr = old
	captured, _ := io.ReadAll(reader)
	if code != 3 {
		t.Fatalf("compare gate exit = %d, stderr = %s", code, captured)
	}
	text := string(captured)
	if !strings.Contains(text, "compare/missing") && !strings.Contains(text, "compare/value_discrepancy") {
		t.Fatalf("CLI omitted gate attribution: %s", text)
	}
	if strings.Contains(text, "SECRET_EXPECTED") || strings.Contains(text, "SECRET_ACTUAL") {
		t.Fatalf("CLI leaked finding cell values: %s", text)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("finding gate wrote output: %v", err)
	}
	matches, err := filepath.Glob(filepath.Join(dir, "*.html"))
	if err != nil || len(matches) != 0 {
		t.Fatalf("finding gate created incidental reports: %v", matches)
	}
}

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
	recipe := write("recipe.yaml", `version: workflow.v1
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

	st, err := store.Open(filepath.Join(dataDir, "datamancer.db"))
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
		if rejected.Status != domain.RunStatusFailed || rejected.PreviousRunID != runs[2].ID || len(rejected.Drift) == 0 || rejected.OutputDatasetID != "" || len(rejected.StepDatasetIDs) != 0 {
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
	recipe := write("recipe.yaml", `version: workflow.v1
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
	recipe := write("recipe.yaml", `version: workflow.v1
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

func TestExpandOutputTemplate(t *testing.T) {
	now := time.Date(2025, 2, 7, 9, 0, 0, 0, time.UTC)
	got := server.ExpandOutputTemplate("out/{input}-{yyyy-mm}.csv", "/data/orders-feb.csv", now)
	if got != "out/orders-feb-2025-02.csv" {
		t.Fatalf("got %q", got)
	}
	if got := server.ExpandOutputTemplate("{yyyy}/{mm}/{dd}/{yyyy-mm-dd}.parquet", "x.csv", now); got != "2025/02/07/2025-02-07.parquet" {
		t.Fatalf("got %q", got)
	}
}

// --report writes an HTML report for successful and failed runs alike.
func TestRunCommandWritesReport(t *testing.T) {
	dir := t.TempDir()
	recipe := filepath.Join(dir, "recipe.yaml")
	if err := os.WriteFile(recipe, []byte(`version: workflow.v1
name: Reported <orders>
steps:
  - {id: emails, type: transform, name: Blank bad emails, op: validate_email, column: email}
  - {id: unique, type: transform, op: assert, params: {check: unique, columns: [id]}}
`), 0600); err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(dir, "in.csv")
	if err := os.WriteFile(input, []byte("id,email\n1,a@x.io\n2,nope\n"), 0600); err != nil {
		t.Fatal(err)
	}
	report := filepath.Join(dir, "run.html")
	args := []string{"--recipe", recipe, "--input", input, "--out", filepath.Join(dir, "{input}-clean.csv"), "--data-dir", filepath.Join(dir, "data"), "--report", report}
	if code := runCommand(args); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if _, err := os.Stat(filepath.Join(dir, "in-clean.csv")); err != nil {
		t.Fatalf("templated output not written: %v", err)
	}
	html, err := os.ReadFile(report)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Reported &lt;orders&gt;", "Succeeded", "Blank bad emails", "1 in <code>email</code>", "No earlier successful run; this input is now the baseline", "in-clean.csv"} {
		if !strings.Contains(string(html), want) {
			t.Errorf("report lacks %q", want)
		}
	}
	if err := os.WriteFile(input, []byte("id,email\n1,a@x.io\n1,b@x.io\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if code := runCommand(args); code != 3 {
		t.Fatalf("failed check: exit %d", code)
	}
	if html, _ := os.ReadFile(report); !strings.Contains(string(html), "check failed: 1 duplicate value(s) of id") {
		t.Errorf("failed-run report lacks the check message")
	}
}

// The CLI's exit codes are a public contract for schedulers and scripts.
func TestRunCommandExitCodes(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	recipe := write("recipe.yaml", "version: workflow.v1\nname: Exit codes\ninputs:\n  - {id: main, columns: [{name: name, type: string, required: true}]}\nsteps:\n  - {id: trim, type: transform, column: name, op: trim}\n")
	implicit := write("implicit.yaml", "version: workflow.v1\nname: Captured contract\nsteps:\n  - {id: trim, type: transform, column: name, op: trim}\n")
	good := write("good.csv", "name\n Ada \n")
	renamed := write("renamed.csv", "customer\n Ada \n")
	data := filepath.Join(dir, "data")
	out := filepath.Join(dir, "out.csv")
	cases := []struct {
		name string
		args []string
		want int
	}{
		{"no arguments", nil, exitUsage},
		{"help", []string{"--help"}, exitOK},
		{"missing input", []string{"--recipe", recipe, "--out", out}, exitUsage},
		{"both --out and --target-file", []string{"--recipe", recipe, "--input", good, "--out", out, "--target-file", "t.json"}, exitUsage},
		{"unknown flag", []string{"--recipe", recipe, "--input", good, "--out", out, "--nope"}, exitUsage},
		{"unreadable recipe", []string{"--recipe", filepath.Join(dir, "missing.yaml"), "--input", good, "--out", out, "--data-dir", data}, exitFailed},
		{"success", []string{"--recipe", recipe, "--input", good, "--out", out, "--data-dir", data}, exitOK},
		{"renamed column needs review", []string{"--recipe", recipe, "--input", renamed, "--out", out, "--data-dir", data}, exitNeedsReview},
		{"first run captures an undeclared input", []string{"--recipe", implicit, "--input", good, "--out", out, "--data-dir", data}, exitOK},
		{"captured contract needs review after a rename", []string{"--recipe", implicit, "--input", renamed, "--out", out, "--data-dir", data}, exitNeedsReview},
	}
	for _, tc := range cases {
		if got := runCommand(tc.args); got != tc.want {
			t.Errorf("%s: exit %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestRunReason(t *testing.T) {
	gate := &server.FindingGateError{RunID: "r"}
	if got := runReason(gate); got != "gate" {
		t.Errorf("gate reason = %q", got)
	}
	if got := runReason(server.ErrInputDrift); got != "drift" {
		t.Errorf("drift reason = %q", got)
	}
	if got := runReason(errors.New("boom")); got != "failed" {
		t.Errorf("default reason = %q", got)
	}
	if got := summarizeRun(nil, gate); got.Reason != "gate" || got.ExitCode != exitDrift {
		t.Errorf("summary = %+v", got)
	}
}
