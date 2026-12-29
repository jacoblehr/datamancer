package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Command line: an unused column may be missing and is listed on stderr and in
// the JSON summary; a used one stops the run with exit 2.
func TestRunCommandScopesRequiredColumns(t *testing.T) {
	dir := t.TempDir()
	recipe := writeFixture(t, dir, "r.yaml", `version: workflow.v1
name: Column rules
inputs:
  - id: main
steps:
  - {id: trim, type: transform, column: name, op: trim}
`)
	out := filepath.Join(dir, "out.csv")
	run := func(name, body string, extra ...string) (RunSummary, int, string) {
		input := writeFixture(t, dir, name, body)
		original := os.Stderr
		log, err := os.Create(filepath.Join(dir, name+".log"))
		if err != nil {
			t.Fatal(err)
		}
		defer log.Close()
		os.Stderr = log
		defer func() { os.Stderr = original }()
		stdout, code := captureStdout(t, func() int {
			return runCommand(append([]string{"--recipe", recipe, "--input", input, "--out", out, "--data-dir", filepath.Join(dir, "data"), "--json"}, extra...))
		})
		var summary RunSummary
		if err := json.Unmarshal([]byte(stdout), &summary); err != nil {
			t.Fatalf("%s: %v %s", name, err, stdout)
		}
		if _, err := log.Seek(0, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		stderr, err := io.ReadAll(log)
		if err != nil {
			t.Fatal(err)
		}
		return summary, code, string(stderr)
	}
	if summary, code, _ := run("first.csv", "name,notes\nAda,a\n"); code != exitOK {
		t.Fatalf("first: %d %+v", code, summary)
	}
	summary, code, stderr := run("unused.csv", "name,score\nBo,1\n")
	if code != exitOK || !slices.Equal(summary.NotInFile, []string{"notes"}) || !slices.Equal(summary.NewColumns, []string{"score"}) ||
		!slices.Equal(summary.DroppedColumns, []string{"notes"}) {
		t.Fatalf("unused: %d %+v", code, summary)
	}
	for _, line := range []string{"Not in this file (not used): notes", "New in this file: score", "The output no longer includes: notes"} {
		if !strings.Contains(stderr, line) {
			t.Fatalf("stderr lacks %q: %s", line, stderr)
		}
	}
	// The drift gate is separate: a column lost since the last run still holds output.
	run("both.csv", "name,notes\nAda,a\n")
	if summary, code, _ := run("gated.csv", "name\nDi\n", "--fail-on-drift"); code != exitDrift || summary.Reason != "drift" || !slices.Equal(summary.NotInFile, []string{"notes"}) {
		t.Fatalf("gated: %d %+v", code, summary)
	}
	before, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	summary, code, _ = run("used.csv", "full,notes\nCy,a\n")
	after, err := os.ReadFile(out)
	if code != exitNeedsReview || summary.Reason != "needs-review" || err != nil || string(after) != string(before) {
		t.Fatalf("used: %d %+v %v", code, summary, err)
	}
}
