package main

import (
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
