package main

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func TestRunCommandWritesValueFreeReadinessReport(t *testing.T) {
	for name, tc := range map[string]struct {
		actual, tolerance, shown string
		code                     int
	}{
		"passed within tolerance": {"id,amount\nSECRETKEY1,4242.54\n", ", absolute: 0.05, relative: 0.001", "<code>amount</code>: absolute 0.05 relative 0.001;", 0},
		"blocked exact":           {"id,amount\nSECRETKEY1,9797.97\nSECRETKEY2,9696.96\n", "", "None (exact comparison)", 3},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			write := func(name, body string) string {
				t.Helper()
				path := filepath.Join(dir, name)
				if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
				return path
			}
			recipe := write("secretrecipe.yaml", `version: workflow.v1
name: Readiness
inputs:
  - id: main
  - id: actual
steps:
  - id: compare
    op: compare
    params:
      input: actual
      keys: [{expected: id, actual: id}]
      fields: [{expected: amount, actual: amount`+tc.tolerance+`}]
`)
			expected := write("secretlegacy.csv", "id,amount\nSECRETKEY1,4242.53\n")
			actual := write("secretreplacement.csv", tc.actual)
			// An existing world-readable file is replaced, not written through.
			ready := write("ready.html", "old")
			if err := os.Chmod(ready, 0o644); err != nil {
				t.Fatal(err)
			}
			code := runCommand([]string{"--recipe", recipe, "--input", expected, "--input", "actual=" + actual,
				"--out", filepath.Join(dir, "secretout.csv"), "--data-dir", filepath.Join(dir, "data"), "--readiness-report", ready})
			if code != tc.code {
				t.Fatalf("exit = %d, want %d", code, tc.code)
			}
			html, err := os.ReadFile(ready)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(html), tc.shown) {
				t.Errorf("tolerance %q missing:\n%s", tc.shown, html)
			}
			searchable := withoutReadinessIDs(t, string(html))
			for _, secret := range []string{"4242", "9797", "9696", "SECRET", "secret", dir, ".csv", ".yaml"} {
				if strings.Contains(searchable, secret) {
					t.Errorf("readiness report leaks %q:\n%s", secret, html)
				}
			}
			info, err := os.Stat(ready)
			if err != nil {
				t.Fatal(err)
			}
			if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
				t.Errorf("mode = %v, want 0600", info.Mode().Perm())
			}
		})
	}
}

// readinessIDs are the report's only random or hashed text, each in its one
// place and exact shape.
var readinessIDs = []*regexp.Regexp{
	regexp.MustCompile(`Run <code>[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}</code>`),
	regexp.MustCompile(`Recipe fingerprint: <code>[0-9a-f]{64}</code>`),
	regexp.MustCompile(`Input fingerprint: <code>[0-9a-f]{64}</code>`),
}

// withoutReadinessIDs removes those fields so that a search for numeric input
// values cannot match their digits by chance (a run ID "2b979702-..." once
// matched "9797"). Anything else in their place fails here.
func withoutReadinessIDs(t *testing.T, html string) string {
	t.Helper()
	for _, id := range readinessIDs {
		if found := len(id.FindAllString(html, -1)); found != 1 {
			t.Fatalf("readiness report has %d matches of %s:\n%s", found, id, html)
		}
		html = id.ReplaceAllString(html, "")
	}
	return html
}

func TestRunCommandRefusesAReadinessReportThatIsNotHTML(t *testing.T) {
	code := runCommand([]string{"--recipe", "r.yaml", "--input", "in.csv", "--out", "out.csv", "--readiness-report", "in.csv"})
	if code != exitUsage {
		t.Fatalf("exit = %d, want %d", code, exitUsage)
	}
}
