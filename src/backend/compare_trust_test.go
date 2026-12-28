package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunCommandCompareReportWordingAndRowsIn(t *testing.T) {
	dir := t.TempDir()
	recipe := writeFixture(t, dir, "r.yaml", `version: workflow.v1
name: Trust
inputs:
  - id: main
    columns:
      - {name: id, type: string}
      - {name: amount, type: float}
  - id: actual
steps:
  - id: compare
    name: Compare
    op: compare
    params:
      input: actual
      keys: [{expected: id, actual: id}]
      fields: [{expected: amount, actual: amount, absolute: 0.5}]
      reference_steps:
        - {op: assert, params: {check: row_count, min: 2}}
      fail_on: [tolerated]
`)
	expected := writeFixture(t, dir, "legacy.csv", "id,amount\n1,1.0\n2,2.0\n")
	tolerated := writeFixture(t, dir, "tolerated.csv", "id,amount\n1,1.1\n2,2.0\n")
	exact := writeFixture(t, dir, "exact.csv", "id,amount\n1,1.0\n2,2.0\n")
	short := writeFixture(t, dir, "short.csv", "id,amount\n1,1.0\n")
	data := filepath.Join(dir, "data")

	run := func(actual, report string) (RunSummary, string, int) {
		reader, writer, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		old := os.Stderr
		os.Stderr = writer
		stdout, code := captureStdout(t, func() int {
			return runCommand([]string{"--recipe", recipe, "--input", expected, "--input", "actual=" + actual,
				"--out", filepath.Join(dir, "out.csv"), "--report", report, "--data-dir", data, "--json"})
		})
		os.Stderr = old
		_ = writer.Close()
		stderr, err := io.ReadAll(reader)
		if err != nil {
			t.Fatal(err)
		}
		var summary RunSummary
		if err := json.Unmarshal([]byte(stdout), &summary); err != nil {
			t.Fatalf("decode %q: %v; stderr=%s", stdout, err, stderr)
		}
		return summary, string(stderr), code
	}
	read := func(path string) string {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	expectText := func(text string, wants ...string) {
		t.Helper()
		for _, want := range wants {
			if !strings.Contains(text, want) {
				t.Errorf("missing %q in %s", want, text)
			}
		}
	}

	failedReport := filepath.Join(dir, "failed.html")
	summary, stderr, code := run(tolerated, failedReport)
	if code != exitDrift || summary.RowsIn != 2 || summary.RowsOut != 0 {
		t.Fatalf("code=%d rowsIn=%d rowsOut=%d stderr=%s", code, summary.RowsIn, summary.RowsOut, stderr)
	}
	expectText(read(failedReport),
		"Blocking policy (<code>fail_on</code>): <code>tolerated</code>",
		"No earlier successful run; this input was not saved as a baseline.",
		"Paired by key", "including 1 within tolerance", "total includes 1 within tolerance", "<td>tolerated</td>")

	// The reference_steps row-count check gates a short replacement.
	summary, stderr, code = run(short, filepath.Join(dir, "short.html"))
	if code != exitDrift || summary.RowsIn != 2 {
		t.Fatalf("short reference: code=%d rowsIn=%d stderr=%s", code, summary.RowsIn, stderr)
	}

	passedReport := filepath.Join(dir, "passed.html")
	_, stderr, code = run(exact, passedReport)
	if code != exitOK {
		t.Fatalf("code=%d stderr=%s", code, stderr)
	}
	expectText(stderr, "2 rows in → 0 findings written →")
	expectText(read(passedReport), "No earlier successful run; this input is now the baseline.",
		"2 rows in → <strong>0 findings written</strong>")
}

// Steps after compare publish ordinary rows, so only a final compare is
// described as writing findings.
func TestRunCommandCompareOutputLabelFollowsTheLastEnabledStep(t *testing.T) {
	for name, tc := range map[string]struct {
		enabled bool
		want    string
	}{
		"later step":          {true, "rows out"},
		"later step disabled": {false, "findings written"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			recipe := writeFixture(t, dir, "r.yaml", fmt.Sprintf(`version: workflow.v1
name: Label
inputs:
  - id: main
    columns:
      - {name: id, type: string}
      - {name: amount, type: string}
  - id: actual
steps:
  - id: compare
    name: Compare
    op: compare
    params:
      input: actual
      keys: [{expected: id, actual: id}]
      fail_on: []
  - id: keep
    name: Keep
    op: sort_rows
    enabled: %t
    params: {column: category}
`, tc.enabled))
			expected := writeFixture(t, dir, "legacy.csv", "id,amount\n1,a\n2,b\n")
			actual := writeFixture(t, dir, "replacement.csv", "id,amount\n1,a\n3,c\n")
			report := filepath.Join(dir, "report.html")

			reader, writer, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			old := os.Stderr
			os.Stderr = writer
			code := runCommand([]string{"--recipe", recipe, "--input", expected, "--input", "actual=" + actual,
				"--out", filepath.Join(dir, "out.csv"), "--report", report, "--data-dir", filepath.Join(dir, "data")})
			os.Stderr = old
			_ = writer.Close()
			stderr, err := io.ReadAll(reader)
			if err != nil {
				t.Fatal(err)
			}
			html, err := os.ReadFile(report)
			if code != exitOK || err != nil {
				t.Fatalf("code=%d err=%v stderr=%s", code, err, stderr)
			}
			if !strings.Contains(string(stderr), " "+tc.want+" →") || !strings.Contains(string(html), " "+tc.want+"</strong>") {
				t.Fatalf("want %q; stderr=%s html=%s", tc.want, stderr, html)
			}
		})
	}
}
