package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// captureStdout runs fn and returns what it wrote to os.Stdout.
func captureStdout(t *testing.T, fn func() int) (string, int) {
	t.Helper()
	original := os.Stdout
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = writer
	done := make(chan string)
	go func() {
		var buf bytes.Buffer
		_, _ = io.Copy(&buf, reader)
		done <- buf.String()
	}()
	code := fn()
	os.Stdout = original
	_ = writer.Close()
	return <-done, code
}

func writeFixture(t *testing.T, dir, name, text string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

const agentRecipe = `version: workflow.v1
name: Agent preview
inputs:
  - id: main
steps:
  - {id: trim, type: transform, column: name, op: trim}
  - {id: mail, type: transform, column: email, op: validate_email}
`

func TestStepsAndSchemaCommandsEmitJSON(t *testing.T) {
	out, code := captureStdout(t, func() int { return stepsCommand([]string{"--json"}) })
	var steps struct {
		Steps       []map[string]any `json:"steps"`
		Expressions map[string]any   `json:"expressions"`
	}
	if code != exitOK || json.Unmarshal([]byte(out), &steps) != nil || len(steps.Steps) < 20 || steps.Expressions == nil {
		t.Fatalf("steps --json: code %d, %d steps, output %.200s", code, len(steps.Steps), out)
	}
	out, code = captureStdout(t, func() int { return schemaCommand(nil) })
	var schema map[string]any
	if code != exitOK || json.Unmarshal([]byte(out), &schema) != nil || schema["$schema"] == nil {
		t.Fatalf("schema: code %d, output %.200s", code, out)
	}
}

func TestValidateCommandExitCodesAndJSON(t *testing.T) {
	dir := t.TempDir()
	good := writeFixture(t, dir, "good.yaml", agentRecipe)
	bad := writeFixture(t, dir, "bad.yaml", strings.Replace(agentRecipe, "op: trim", "op: trimm", 1))
	out, code := captureStdout(t, func() int { return validateCommand([]string{"--recipe", good, "--json"}) })
	if code != exitOK || !strings.Contains(out, `"valid": true`) {
		t.Fatalf("good recipe: code %d, %s", code, out)
	}
	out, code = captureStdout(t, func() int { return validateCommand([]string{"--recipe", bad, "--json"}) })
	if code != exitFailed || !strings.Contains(out, `"step": 1`) || !strings.Contains(out, "unknown operation") {
		t.Fatalf("bad recipe: code %d, %s", code, out)
	}
	if code := validateCommand(nil); code != exitUsage {
		t.Fatalf("missing flags: code %d", code)
	}
}

func TestInspectOmitsCellValuesUnlessAsked(t *testing.T) {
	dir := t.TempDir()
	input := writeFixture(t, dir, "in.csv", "name,email\nAda,ada@example.com\nBob,not-an-email\nAda,ada@example.com\n")
	out, code := captureStdout(t, func() int { return inspectCommand([]string{"--input", input}) })
	if code != exitOK || !strings.Contains(out, `"rows": 3`) || !strings.Contains(out, `"samplesIncluded": false`) {
		t.Fatalf("inspect: code %d, %s", code, out)
	}
	for _, secret := range []string{"ada@example.com", "not-an-email", "Bob"} {
		if strings.Contains(out, secret) {
			t.Errorf("inspect without --samples leaked %q", secret)
		}
	}
	withSamples, code := captureStdout(t, func() int { return inspectCommand([]string{"--input", input, "--samples"}) })
	if code != exitOK || !strings.Contains(withSamples, "ada@example.com") {
		t.Fatalf("inspect --samples: code %d, %s", code, withSamples)
	}
}

func TestPreviewReturnsBoundedResultAndStepCounts(t *testing.T) {
	dir := t.TempDir()
	recipe := writeFixture(t, dir, "r.yaml", agentRecipe)
	input := writeFixture(t, dir, "in.csv", "name,email\n Ada ,ada@example.com\nBob,nope\nCy,cy@example.com\n")
	out, code := captureStdout(t, func() int {
		return previewCommand([]string{"--recipe", recipe, "--input", input, "--limit", "2"})
	})
	var result PreviewResult
	if err := json.Unmarshal([]byte(out), &result); err != nil || code != exitOK {
		t.Fatalf("preview: code %d, err %v, %s", code, err, out)
	}
	if !result.OK || result.RowsIn != 3 || result.RowsOut != 3 || len(result.Rows) != 2 || !result.Truncated {
		t.Fatalf("unexpected preview: %+v", result)
	}
	if len(result.Steps) != 2 || result.Steps[1].Emptied["email"] != 1 {
		t.Fatalf("step counts: %+v", result.Steps)
	}
	if result.Rows[0][0] != "Ada" {
		t.Errorf("first row not trimmed: %v", result.Rows[0])
	}
	// Preview must leave no output beside the input or in the working dir.
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Errorf("preview wrote files into the input directory: %v", entries)
	}
}

func TestPreviewReportsInvalidRecipeAndFailedChecks(t *testing.T) {
	dir := t.TempDir()
	input := writeFixture(t, dir, "in.csv", "id\n1\n1\n")
	invalid := writeFixture(t, dir, "invalid.yaml", "version: workflow.v1\nname: x\nsteps:\n  - {id: a, type: transform, op: nope}\n")
	out, code := captureStdout(t, func() int { return previewCommand([]string{"--recipe", invalid, "--input", input}) })
	if code != exitFailed || !strings.Contains(out, "recipe is not valid") {
		t.Fatalf("invalid recipe: code %d, %s", code, out)
	}
	check := writeFixture(t, dir, "check.yaml", `version: workflow.v1
name: Unique check
inputs:
  - id: main
steps:
  - id: unique
    type: transform
    op: assert
    params: {check: unique, columns: [id]}
`)
	out, code = captureStdout(t, func() int { return previewCommand([]string{"--recipe", check, "--input", input}) })
	if code != exitDrift || !strings.Contains(out, `"ok": false`) {
		t.Fatalf("failed check: code %d, %s", code, out)
	}
}

func TestRunJSONSummary(t *testing.T) {
	dir := t.TempDir()
	recipe := writeFixture(t, dir, "r.yaml", agentRecipe)
	input := writeFixture(t, dir, "in.csv", "name,email\nAda,ada@example.com\n")
	out := filepath.Join(dir, "out.csv")
	stdout, code := captureStdout(t, func() int {
		return runCommand([]string{"--recipe", recipe, "--input", input, "--out", out, "--data-dir", filepath.Join(dir, "data"), "--json"})
	})
	var summary RunSummary
	if err := json.Unmarshal([]byte(stdout), &summary); err != nil || code != exitOK || !summary.OK || summary.RowsOut != 1 || summary.Output == "" {
		t.Fatalf("run --json: code %d, err %v, %s", code, err, stdout)
	}
}

func TestGenerateDraftsRecipeFromIssueScan(t *testing.T) {
	dir := t.TempDir()
	input := writeFixture(t, dir, "customers.csv", "name,email\n Ada ,ada@example.com\nBob,bob@example.com\n Cy ,cy@example.com\n Ada ,ada@example.com\n")
	out := filepath.Join(dir, "draft.yaml")
	if _, code := captureStdout(t, func() int { return generateCommand([]string{"--input", input, "--out", out}) }); code != exitOK {
		t.Fatalf("generate: code %d", code)
	}
	draft, err := os.ReadFile(out)
	if err != nil || !strings.Contains(string(draft), "op: trim") {
		t.Fatalf("draft: %v\n%s", err, draft)
	}
	if _, code := captureStdout(t, func() int { return generateCommand([]string{"--input", input, "--out", out}) }); code == exitOK {
		t.Error("generate overwrote an existing --out file")
	}
	// The draft runs and previews like any hand-written recipe.
	preview, code := captureStdout(t, func() int { return previewCommand([]string{"--recipe", out, "--input", input}) })
	if code != exitOK || !strings.Contains(preview, `"ok": true`) {
		t.Fatalf("generated recipe does not preview: code %d, %s", code, preview)
	}
	var result PreviewResult
	if err := json.Unmarshal([]byte(preview), &result); err != nil || result.RowsOut != 3 {
		t.Errorf("expected duplicates removed (3 rows), got %+v", result.RowsOut)
	}
}

// A draft must run on the file it was generated from. Types in the contract
// once blocked three of these samples at binding.
func TestGeneratedDraftsPreviewOnTheShippedSamples(t *testing.T) {
	for _, sample := range []string{
		"../../examples/sample-contacts/contacts-2025-q1.csv",
		"../../examples/sample-orders/orders-2025-01.csv",
		"../../examples/sample-inventory/stock-2025-05.csv",
		"../../examples/sample-reconciliation/statement-2025-01.csv",
		"../../examples/monthly-customers.csv",
	} {
		out := filepath.Join(t.TempDir(), "draft.yaml")
		if _, code := captureStdout(t, func() int { return generateCommand([]string{"--input", sample, "--out", out}) }); code != exitOK {
			t.Errorf("%s: generate exit %d", sample, code)
			continue
		}
		preview, code := captureStdout(t, func() int { return previewCommand([]string{"--recipe", out, "--input", sample}) })
		if code != exitOK {
			t.Errorf("%s: the draft does not run on its own file: %s", sample, preview)
		}
	}
}

// A stand-in `claude` proves the CLI path end to end: prompt out, recipe in,
// validated, no cell values sent.
func TestGenerateWithAIRefinesThroughTheLoggedInCLI(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script stand-in")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	sent := filepath.Join(dir, "sent.txt")
	script := "#!/bin/sh\ncat > " + sent + "\ncat <<'EOF'\nversion: workflow.v1\nname: refined\ninputs:\n  - id: main\nsteps:\n  - {id: t, type: transform, op: trim, column: name}\nEOF\n"
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	input := writeFixture(t, dir, "people.csv", "name,email\n Ada ,ada@example.com\nBob,bob@example.com\n")
	out, code := captureStdout(t, func() int {
		return generateCommand([]string{"--input", input, "--ai", "claude", "--goal", "tidy names", "--json"})
	})
	var draft struct {
		Recipe     string `json:"recipe"`
		Validation struct {
			Valid bool `json:"valid"`
		} `json:"validation"`
	}
	if err := json.Unmarshal([]byte(out), &draft); err != nil || code != exitOK || !draft.Validation.Valid || !strings.Contains(draft.Recipe, "name: refined") {
		t.Fatalf("generate --ai: code %d, err %v, %s", code, err, out)
	}
	raw, _ := os.ReadFile(sent)
	if !strings.Contains(string(raw), "Goal: tidy names") {
		t.Error("the goal was not sent")
	}
	for _, secret := range []string{"ada@example.com", "bob@example.com"} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("a cell value reached the provider: %q", secret)
		}
	}
	if _, code := captureStdout(t, func() int { return generateCommand([]string{"--input", input, "--ai", "rm"}) }); code == exitOK {
		t.Error("an unknown provider kind was accepted")
	}
}
