package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// recipeCase is one regression case: a directory holding case.json. Relative
// paths resolve against that directory. Input "" is the primary input.
type recipeCase struct {
	Inputs map[string]string `json:"inputs"`
	Exit   int               `json:"exit"`   // expected exit code of the run (default 0)
	Expect string            `json:"expect"` // expected output file; omit when the run must export nothing
}

// testCommand checks a recipe's structure and, with --cases, runs it against
// each case directory and compares exit codes and output bytes, so a changed
// recipe fails before deployment. Each case gets a fresh data directory: no
// contract or baseline carries over.
func testCommand(args []string) int {
	flags := flag.NewFlagSet("test", flag.ContinueOnError)
	recipePath := flags.String("recipe", "", "workflow recipe (YAML, workflow.v1)")
	casesDir := flags.String("cases", "", "directory of case folders, each holding case.json")
	asJSON := flags.Bool("json", false, "print a JSON report on stdout")
	if err := flags.Parse(args); err != nil || *recipePath == "" || flags.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: datamancer-backend test --recipe FILE [--cases DIR] [--json]")
		return exitUsage
	}
	// Every test starts with the structural check; without cases it is the
	// whole test, and it needs no data.
	if code := validateRecipe(*recipePath, *asJSON, *casesDir != ""); code != exitOK || *casesDir == "" {
		return code
	}
	entries, err := os.ReadDir(*casesDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "datamancer:", err)
		return exitFailed
	}
	failed, total := 0, 0
	type caseResult struct {
		Name    string `json:"name"`
		OK      bool   `json:"ok"`
		Message string `json:"message,omitempty"`
	}
	results := []caseResult{}
	for _, e := range entries {
		dir := filepath.Join(*casesDir, e.Name())
		if !e.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, "case.json")); err != nil {
			continue
		}
		total++
		msg := runRecipeCase(*recipePath, dir)
		results = append(results, caseResult{Name: e.Name(), OK: msg == "", Message: msg})
		if msg != "" {
			failed++
			fmt.Fprintf(os.Stderr, "FAIL %s\n%s\n", e.Name(), msg)
		} else {
			fmt.Fprintf(os.Stderr, "ok   %s\n", e.Name())
		}
	}
	if total == 0 {
		fmt.Fprintln(os.Stderr, "datamancer: no cases found (each folder needs a case.json)")
		return exitUsage
	}
	if *asJSON {
		if err := writeJSON(map[string]any{"ok": failed == 0, "total": total, "failed": failed, "cases": results}); err != nil {
			fmt.Fprintln(os.Stderr, "datamancer:", err)
		}
	}
	if failed > 0 {
		fmt.Fprintf(os.Stderr, "datamancer: %d of %d cases failed\n", failed, total)
		return exitFailed
	}
	return exitOK
}

// runRecipeCase returns "" when the case passes, or a description of why not.
func runRecipeCase(recipe, dir string) string {
	raw, err := os.ReadFile(filepath.Join(dir, "case.json"))
	if err != nil {
		return err.Error()
	}
	var c recipeCase
	if err := json.Unmarshal(raw, &c); err != nil {
		return "case.json: " + err.Error()
	}
	if len(c.Inputs) == 0 {
		return "case.json: no inputs"
	}
	scratch, err := os.MkdirTemp("", "datamancer-case-")
	if err != nil {
		return err.Error()
	}
	defer os.RemoveAll(scratch)
	out := filepath.Join(scratch, "out.csv")
	args := []string{"--recipe", recipe, "--out", out, "--data-dir", filepath.Join(scratch, "data")}
	for name, path := range c.Inputs {
		if !filepath.IsAbs(path) {
			path = filepath.Join(dir, path)
		}
		if name == "" {
			args = append(args, "--input", path)
		} else {
			args = append(args, "--input", name+"="+path)
		}
	}
	if code := runCommand(args); code != c.Exit {
		return fmt.Sprintf("  exit code %d, want %d", code, c.Exit)
	}
	got, readErr := os.ReadFile(out)
	if c.Expect == "" {
		if readErr == nil {
			return "  run exported output but none was expected"
		}
		return ""
	}
	want, err := os.ReadFile(filepath.Join(dir, c.Expect))
	if err != nil {
		return err.Error()
	}
	if readErr != nil {
		return "  no output was exported"
	}
	return lineDiff(string(want), string(got))
}

// lineDiff reports lines only in want ("-") or only in got ("+"), or "" if equal.
func lineDiff(want, got string) string {
	if want == got {
		return ""
	}
	count := func(s string) map[string]int {
		m := map[string]int{}
		for l := range strings.SplitSeq(strings.TrimRight(s, "\n"), "\n") {
			m[l]++
		}
		return m
	}
	w, g := count(want), count(got)
	var lines []string
	for l, n := range w {
		if n > g[l] {
			lines = append(lines, "  - "+l)
		}
	}
	for l, n := range g {
		if n > w[l] {
			lines = append(lines, "  + "+l)
		}
	}
	sort.Strings(lines)
	if len(lines) == 0 {
		lines = append(lines, "  rows are the same but in a different order or with different line endings")
	}
	return strings.Join(lines, "\n")
}
