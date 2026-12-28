package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunCommandRefusesOutputThatIsAnInput(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Chdir(dir)
	const source = "id,value\n1, a \n"
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("recipe.yaml", "version: workflow.v1\nname: Output guard\nsteps:\n  - id: trim\n    op: trim\n    column: value\n")
	write("in.csv", source)
	write("other.csv", source)
	if err := os.Mkdir("sub", 0700); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (int, string) {
		t.Helper()
		reader, writer, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		old := os.Stderr
		os.Stderr = writer
		code := runCommand(append([]string{"--recipe", "recipe.yaml", "--data-dir", filepath.Join(dir, "data")}, args...))
		os.Stderr = old
		_ = writer.Close()
		text, _ := io.ReadAll(reader)
		_ = reader.Close()
		return code, string(text)
	}
	refused := func(t *testing.T, out, victim string, inputs ...string) {
		t.Helper()
		args := []string{"--out", out}
		for _, input := range inputs {
			args = append(args, "--input", input)
		}
		code, text := run(args...)
		if code != exitUsage || !strings.Contains(text, "is the same file as --input") ||
			!strings.Contains(text, strings.ReplaceAll(filepath.Base(out), "{input}", "in")) ||
			!strings.Contains(text, filepath.Base(inputs[len(inputs)-1][strings.Index(inputs[len(inputs)-1], "=")+1:])) {
			t.Fatalf("--out %s: exit = %d, stderr = %s", out, code, text)
		}
		if got, err := os.ReadFile(victim); err != nil || string(got) != source {
			t.Fatalf("source changed: %q, %v", got, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "data")); !os.IsNotExist(err) {
			t.Fatalf("refused run opened the data directory: %v", err)
		}
	}
	absolute := filepath.Join(dir, "in.csv")

	t.Run("same path", func(t *testing.T) { refused(t, "in.csv", "in.csv", "in.csv") })
	t.Run("relative and absolute", func(t *testing.T) {
		refused(t, "sub/../in.csv", absolute, absolute)
		refused(t, absolute, "in.csv", "in.csv")
	})
	t.Run("placeholder", func(t *testing.T) { refused(t, "{input}.csv", "in.csv", "in.csv") })
	t.Run("named input", func(t *testing.T) { refused(t, "other.csv", "other.csv", "in.csv", "extra=other.csv") })
	t.Run("hard link", func(t *testing.T) {
		if err := os.Link("in.csv", "hard.csv"); err != nil {
			t.Skip("hard links unavailable:", err)
		}
		refused(t, "hard.csv", "in.csv", "in.csv")
	})
	t.Run("symlink", func(t *testing.T) {
		if err := os.Symlink("in.csv", "link.csv"); err != nil {
			t.Skip("symlinks unavailable:", err)
		}
		refused(t, "link.csv", "in.csv", "in.csv")
		refused(t, "in.csv", "link.csv", "link.csv")
	})
	t.Run("pattern", func(t *testing.T) {
		refused(t, "in.csv", "in.csv", "*.csv")
		refused(t, "other.csv", "other.csv", "in.csv", "extra=o*.csv")
		// b[1].csv alone is read literally; beside a1.csv, a[1].csv reads a1.csv.
		write("b[1].csv", source)
		refused(t, "b[1].csv", "b[1].csv", "b[1].csv")
		write("a1.csv", source)
		write("a[1].csv", source)
		refused(t, "a1.csv", "a1.csv", "a[1].csv")
		write("unmatched.csv", "stale\n")
		if code, text := run("--input", "i*.csv", "--out", "unmatched.csv"); code != exitOK {
			t.Fatalf("pattern not matching the output: exit = %d, stderr = %s", code, text)
		}
		if err := os.RemoveAll(filepath.Join(dir, "data")); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("letter case", func(t *testing.T) {
		if _, err := os.Stat("IN.CSV"); err != nil {
			t.Skip("case-sensitive filesystem")
		}
		refused(t, "IN.CSV", "in.csv", "in.csv")
	})

	t.Run("reports", func(t *testing.T) {
		for _, link := range []string{"report-link.html", "in-link.html"} {
			if err := os.Symlink("in.csv", link); err != nil {
				t.Skip("symlinks unavailable:", err)
			}
		}
		for _, c := range []struct{ flag, path, input string }{
			{"--report", "in.csv", "in.csv"},
			{"--report", "sub/../in.csv", absolute},
			{"--report", "{input}.csv", "in.csv"},
			{"--report", "report-link.html", "in.csv"},
			{"--report", "in.csv", "*.csv"},
			{"--readiness-report", "report-link.html", "in.csv"},
			{"--readiness-report", "report-link.html", "i*.csv"},
			{"--readiness-report", "{input}-link.html", "in.csv"},
			{"--lineage", absolute, "in.csv"},
			{"--lineage", "{input}.csv", "in.csv"},
			{"--lineage", "report-link.html", "in.csv"},
			{"--lineage", "other.csv", "extra=o*.csv"},
		} {
			args := []string{"--input", c.input, "--out", "fresh.csv", c.flag, c.path}
			name := c.input[strings.Index(c.input, "=")+1:]
			switch {
			case strings.HasPrefix(c.input, "extra="):
				args = append(args, "--input", "in.csv")
			}
			written := strings.ReplaceAll(c.path, "{input}", "in")
			code, text := run(args...)
			if code != exitUsage || !strings.Contains(text, fmt.Sprintf("%s %q is the same file as --input %q", c.flag, written, name)) {
				t.Fatalf("%s %s: exit = %d, stderr = %s", c.flag, c.path, code, text)
			}
			if got, err := os.ReadFile("in.csv"); err != nil || string(got) != source {
				t.Fatalf("source changed: %q, %v", got, err)
			}
			for _, untouched := range []string{"data", "fresh.csv"} {
				if _, err := os.Stat(untouched); !os.IsNotExist(err) {
					t.Fatalf("refused run created %s: %v", untouched, err)
				}
			}
		}
		// Reports that are not inputs are written, then replaced on the next run.
		for range 2 {
			code, text := run("--input", "in.csv", "--out", "good.csv", "--report", "{input}-run.html",
				"--readiness-report", "ready.html", "--lineage", "lineage.json")
			if code != exitOK {
				t.Fatalf("writing reports: exit = %d, stderr = %s", code, text)
			}
		}
		for _, name := range []string{"in-run.html", "ready.html", "lineage.json"} {
			if _, err := os.Stat(name); err != nil {
				t.Fatal(err)
			}
		}
	})

	// Any other existing output is still replaced, run after run.
	write("out.csv", "stale\n")
	for range 2 {
		if code, text := run("--input", "in.csv", "--out", "out.csv"); code != exitOK {
			t.Fatalf("replacing an output: exit = %d, stderr = %s", code, text)
		}
	}
	if got, err := os.ReadFile("out.csv"); err != nil || string(got) == "stale\n" {
		t.Fatalf("output not replaced: %q, %v", got, err)
	}
}

func TestRunCommandRefusesReportsThatReplaceEachOtherOrTheRecipeOrOutput(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Chdir(dir)
	const recipe = "version: workflow.v1\nname: Report guard\nsteps:\n  - id: trim\n    op: trim\n    column: value\n"
	for name, body := range map[string]string{"recipe.yaml": recipe, "in.csv": "id,value\n1, a \n", "old.html": "old"} {
		if err := os.WriteFile(name, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir("sub", 0700); err != nil {
		t.Fatal(err)
	}
	for link, target := range map[string]string{
		"recipe.html": "recipe.yaml", "out.html": "out.csv", "to-ready.html": "ready.html",
		"to-new.html": "new.html", "sub/up.html": "../new.html",
	} {
		if err := os.Symlink(target, link); err != nil {
			t.Skip("symlinks unavailable:", err)
		}
	}
	if err := os.Link("old.html", "hard.html"); err != nil {
		t.Skip("hard links unavailable:", err)
	}
	run := func(args ...string) (int, string) {
		t.Helper()
		reader, writer, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		old := os.Stderr
		os.Stderr = writer
		code := runCommand(append([]string{"--recipe", "recipe.yaml", "--input", "in.csv", "--data-dir", filepath.Join(dir, "data")}, args...))
		os.Stderr = old
		_ = writer.Close()
		text, _ := io.ReadAll(reader)
		_ = reader.Close()
		return code, string(text)
	}
	absolute := func(name string) string { return filepath.Join(dir, name) }
	for _, c := range []struct {
		args           []string
		later, earlier string
	}{
		{[]string{"--report", "recipe.yaml"}, "--report", "--recipe"},
		{[]string{"--report", absolute("recipe.yaml")}, "--report", "--recipe"},
		{[]string{"--readiness-report", "recipe.html"}, "--readiness-report", "--recipe"},
		{[]string{"--lineage", "sub/../recipe.yaml"}, "--lineage", "--recipe"},
		{[]string{"--report", "out.csv"}, "--report", "--out"},
		{[]string{"--readiness-report", "out.html"}, "--readiness-report", "--out"},
		{[]string{"--lineage", absolute("out.csv")}, "--lineage", "--out"},
		{[]string{"--lineage", "{input}.out.csv", "--out", "in.out.csv"}, "--lineage", "--out"},
		{[]string{"--report", "new.html", "--readiness-report", "new.html"}, "--readiness-report", "--report"},
		{[]string{"--report", "to-new.html", "--lineage", "sub/up.html"}, "--lineage", "--report"},
		{[]string{"--report", "to-ready.html", "--readiness-report", "ready.html"}, "--readiness-report", "--report"},
		{[]string{"--report", "old.html", "--lineage", "hard.html"}, "--lineage", "--report"},
		{[]string{"--readiness-report", "ready.html", "--lineage", "to-ready.html"}, "--lineage", "--readiness-report"},
		{[]string{"--readiness-report", "to-new.html", "--lineage", "to-new.html"}, "--lineage", "--readiness-report"},
	} {
		code, text := run(append([]string{"--out", "out.csv"}, c.args...)...)
		if code != exitUsage || !strings.Contains(text, "run: "+c.later+" ") || !strings.Contains(text, "is the same file as "+c.earlier+" ") {
			t.Fatalf("%v: exit = %d, stderr = %s", c.args, code, text)
		}
		for _, untouched := range []string{"data", "out.csv", "in.out.csv", "new.html", "ready.html"} {
			if _, err := os.Stat(untouched); !os.IsNotExist(err) {
				t.Fatalf("%v: refused run created %s: %v", c.args, untouched, err)
			}
		}
		if got, err := os.ReadFile("recipe.yaml"); err != nil || string(got) != recipe {
			t.Fatalf("recipe changed: %q, %v", got, err)
		}
	}
	// Nothing is lost here: devices keep nothing, and the readiness report
	// replaces a symlink or hard link without touching what it pointed to.
	for _, args := range [][]string{
		{"--report", os.DevNull, "--lineage", os.DevNull},
		{"--report", "ready.html", "--readiness-report", "to-ready.html"},
		{"--report", "old.html", "--readiness-report", "hard.html"},
	} {
		if code, text := run(append([]string{"--out", "out.csv"}, args...)...); code != exitOK {
			t.Fatalf("%v: exit = %d, stderr = %s", args, code, text)
		}
	}
	for _, name := range []string{"ready.html", "old.html"} {
		if got, err := os.ReadFile(name); err != nil || !strings.Contains(string(got), "<html") {
			t.Fatalf("%s: %v", name, err)
		}
	}
}
