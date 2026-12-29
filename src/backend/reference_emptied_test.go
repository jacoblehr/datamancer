package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Two empty values compare as equal, so a reference parse that empties values
// must be reported even when the comparison passes.
func TestRunCommandReportsValuesEmptiedByReferenceSteps(t *testing.T) {
	dir := t.TempDir()
	recipe := writeFixture(t, dir, "r.yaml", `version: workflow.v1
name: Reference parse
inputs:
  - id: main
    columns:
      - {name: id, type: string}
      - {name: amount, type: string, max_emptied: 0}
  - id: actual
steps:
  - id: compare
    name: Compare
    op: compare
    params:
      input: actual
      keys: [{expected: id, actual: id}]
      fields: [{expected: amount, actual: amount, expected_expression: "try_cast(amount as decimal(18,2))"}]
      reference_steps:
        - {op: parse_currency, column: amount}
`)
	expected := writeFixture(t, dir, "legacy.csv", "id,amount\n1,\n2,\n3,5.00\n")
	actual := writeFixture(t, dir, "replacement.csv", "id,amount\n1,n/a\n2,unknown\n3,$5.00\n")

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = writer
	stdout, code := captureStdout(t, func() int {
		return runCommand([]string{"--recipe", recipe, "--input", expected, "--input", "actual=" + actual,
			"--out", filepath.Join(dir, "out.csv"), "--data-dir", filepath.Join(dir, "data"), "--json"})
	})
	os.Stderr = old
	_ = writer.Close()
	stderr, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}

	// The contract's emptied-values limit describes the primary data only.
	var summary RunSummary
	if err := json.Unmarshal([]byte(stdout), &summary); err != nil || code != exitOK {
		t.Fatalf("exit %d, err %v\n%s\n%s", code, err, stdout, stderr)
	}
	if len(summary.Steps) != 1 || summary.Steps[0].ReferenceEmptied["amount"] != 2 || len(summary.Steps[0].Emptied) != 0 {
		t.Errorf("step metrics = %+v", summary.Steps)
	}
	const warning = `step "Compare": 2 value(s) became empty in the reference's amount (reference_steps)`
	if !strings.Contains(strings.Join(summary.Warnings, "\n"), warning) || !strings.Contains(string(stderr), warning) {
		t.Errorf("warning missing: %q\n%s", summary.Warnings, stderr)
	}
}

// Only content that a step could not read is a loss: not a blank cell, not an
// added column, and not a blank left by a step that adds no value.
func TestRunCommandReferenceEmptiedIgnoresBlanksThatWereNeverValues(t *testing.T) {
	dir := t.TempDir()
	recipe := writeFixture(t, dir, "r.yaml", `version: workflow.v1
name: Reference blanks
inputs:
  - id: main
  - id: actual
steps:
  - id: compare
    op: compare
    params:
      input: actual
      keys: [{expected: id, actual: id}]
      fields: [{expected: note, actual: note}]
      fail_on: []
      reference_steps:
        - {op: derived, outputColumn: region_manager, params: {expression: "CASE WHEN id = 1 THEN 'Ada' END"}}
        - {op: parse_number, column: amount}
        - {op: parse_number, column: blank}
        - {op: filter_rows, params: {expression: "id < 3"}}
`)
	expected := writeFixture(t, dir, "legacy.csv", "id,note\n1,a\n2,b\n3,c\n")
	actual := writeFixture(t, dir, "replacement.csv", "id,note,amount,blank\n1,a,5,\n2,b,,\" \"\n3,c,7,\n")
	stdout, code := captureStdout(t, func() int {
		return runCommand([]string{"--recipe", recipe, "--input", expected, "--input", "actual=" + actual,
			"--out", filepath.Join(dir, "out.csv"), "--data-dir", filepath.Join(dir, "data"), "--json"})
	})
	var summary RunSummary
	if err := json.Unmarshal([]byte(stdout), &summary); err != nil || code != exitOK {
		t.Fatalf("exit %d, err %v\n%s", code, err, stdout)
	}
	if len(summary.Steps) != 1 || len(summary.Steps[0].ReferenceEmptied) != 0 || len(summary.Warnings) != 0 {
		t.Errorf("false alarm: %+v %q", summary.Steps, summary.Warnings)
	}
}

// A rejected run still says what reference parsing emptied, in --json warnings
// and in the shareable report, which must not read as a clean pass.
func TestRunCommandCarriesReferenceEmptiedToJSONAndReadiness(t *testing.T) {
	for name, tc := range map[string]struct {
		failOn string
		code   int
	}{"passed": {"[]", exitOK}, "rejected": {"[value_discrepancy]", exitDrift}} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			recipe := writeFixture(t, dir, "r.yaml", `version: workflow.v1
name: Reference parse
inputs:
  - id: main
  - id: actual
steps:
  - id: compare
    name: Compare
    op: compare
    params:
      input: actual
      keys: [{expected: id, actual: id}]
      fields: [{expected: amount, actual: amount}]
      fail_on: `+tc.failOn+`
      reference_steps:
        - {op: parse_currency, column: amount}
`)
			expected := writeFixture(t, dir, "legacy.csv", "id,amount\n1,4242.00\n2,5.00\n")
			actual := writeFixture(t, dir, "replacement.csv", "id,amount\n1,SECRETVALUE\n2,$5.00\n")
			ready := filepath.Join(dir, "ready.html")
			stdout, code := captureStdout(t, func() int {
				return runCommand([]string{"--recipe", recipe, "--input", expected, "--input", "actual=" + actual,
					"--out", filepath.Join(dir, "out.csv"), "--data-dir", filepath.Join(dir, "data"), "--json", "--readiness-report", ready})
			})
			var summary RunSummary
			if err := json.Unmarshal([]byte(stdout), &summary); err != nil || code != tc.code {
				t.Fatalf("exit %d, err %v\n%s", code, err, stdout)
			}
			if !strings.Contains(strings.Join(summary.Warnings, "\n"), "1 value(s) became empty in the reference's amount") {
				t.Errorf("warnings = %q", summary.Warnings)
			}
			html, err := os.ReadFile(ready)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{"(reference values were emptied, see below)", "<code>amount</code>: 1;"} {
				if !strings.Contains(string(html), want) {
					t.Errorf("readiness report lacks %q:\n%s", want, html)
				}
			}
			searchable := withoutReadinessIDs(t, string(html))
			for _, secret := range []string{"SECRETVALUE", "4242", dir} {
				if strings.Contains(searchable, secret) {
					t.Errorf("readiness report leaks %q", secret)
				}
			}
		})
	}
}
