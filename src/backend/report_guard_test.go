package main

import (
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"datamancer/src/backend/domain"
)

func TestRunCommandRefusesReportsOnTheTargetOrInTheDataDirectory(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Chdir(dir)
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("recipe.yaml", "version: workflow.v1\nname: Report guard\nsteps:\n  - id: trim\n    op: trim\n    column: value\n")
	write("in.csv", "id,value\n1, a \n")
	targetJSON := func(name string, source domain.DatasetSource) {
		t.Helper()
		source.Type, source.Table = domain.DatasetSourceSQLite, "t"
		body, err := json.Marshal(source)
		if err != nil {
			t.Fatal(err)
		}
		write(name, string(body))
	}
	targetJSON("target.json", domain.DatasetSource{FilePath: "clean.db"})
	targetJSON("dsn.json", domain.DatasetSource{DSN: "file:clean%2Edb?mode=rwc"})
	targetJSON("query.json", domain.DatasetSource{FilePath: "clean.db?_pragma=busy_timeout(1)"})
	targetJSON("linked.json", domain.DatasetSource{FilePath: "db-link"})
	write("clean.db", "")
	for link, target := range map[string]string{
		"to-target.html": "target.json", "to-db.html": "clean.db", "db-link": "real.db",
		"to-data": "data/datasets", "to-new.html": "data/new.html", "to-root": ".",
	} {
		if err := os.Symlink(target, link); err != nil {
			t.Skip("symlinks unavailable:", err)
		}
	}
	snapshot := func() map[string]string {
		t.Helper()
		files := map[string]string{}
		if err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			body := ""
			if entry.Type().IsRegular() {
				data, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				body = string(data)
			}
			files[path] = body
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return files
	}
	run := func(args ...string) (int, string) {
		t.Helper()
		reader, writer, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		old := os.Stderr
		os.Stderr = writer
		code := runCommand(append([]string{"--recipe", "recipe.yaml", "--input", "in.csv"}, args...))
		os.Stderr = old
		_ = writer.Close()
		text, _ := io.ReadAll(reader)
		_ = reader.Close()
		return code, string(text)
	}
	refused := func(flag, path, other string, args ...string) {
		t.Helper()
		before := snapshot()
		code, text := run(append(args, flag, path)...)
		if code != exitUsage || !strings.Contains(text, flag+" ") || !strings.Contains(text, filepath.Base(path)) || !strings.Contains(text, other) {
			t.Errorf("%v %s %s: exit = %d, stderr = %s", args, flag, path, code, text)
		}
		after := snapshot()
		if len(after) != len(before) {
			t.Errorf("%v %s %s: files created or removed", args, flag, path)
		}
		for name, body := range before {
			if after[name] != body {
				t.Errorf("%v %s %s: %s changed", args, flag, path, name)
			}
		}
	}
	to := func(config string) []string { return []string{"--data-dir", "data", "--target-file", config} }
	refused("--report", "target.json", "--target-file", to("target.json")...)
	refused("--lineage", "to-target.html", "--target-file", to("target.json")...)
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		refused("--report", "clean.db"+suffix, "--target-file database", to("target.json")...)
		refused("--lineage", "to-root/clean.db"+suffix, "--target-file database", to("dsn.json")...)
		refused("--lineage", "real.db"+suffix, "--target-file database", to("linked.json")...)
	}
	refused("--readiness-report", "to-db.html", "--target-file database", to("target.json")...)
	refused("--report", "clean.db", "--target-file database", to("query.json")...)

	out := []string{"--data-dir", "data", "--out", "out.csv"}
	insideAll := func() {
		t.Helper()
		for _, path := range []string{
			"data/report.html", "data/datamancer.db", "data/datamancer.db-wal", "data/datasets/x.parquet",
			filepath.Join(dir, "data", "tmp", "deep", "x.json"), "to-data/x.html", "to-new.html", "to-root/data/x.html",
		} {
			other := "data directory"
			if strings.HasPrefix(path, "data/datamancer.db") {
				other = "--data-dir database"
			}
			refused("--lineage", path, other, out...)
		}
		refused("--readiness-report", "data/ready.html", "data directory", out...)
		refused("--report", ".datamancer-cli/run.html", "data directory", "--out", "out.csv") // default data directory
	}
	insideAll() // before the data directory exists

	if code, text := run(append(out, "--report", "ok.html", "--lineage", "data-sibling.json")...); code != exitOK {
		t.Fatalf("exit = %d, stderr = %s", code, text)
	}
	insideAll()
	if err := os.Link("data/datamancer.db", "hard.html"); err != nil {
		t.Skip("hard links unavailable:", err)
	}
	refused("--report", "hard.html", "datamancer.db", out...)
	if err := os.Rename("data/datamancer.db", "moved.db"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../moved.db", "data/datamancer.db"); err != nil {
		t.Fatal(err)
	}
	refused("--report", "moved.db", "database", out...)
	refused("--report", "moved.db-wal", "database", out...)

	if code, text := run(append(to("target.json"), "--report", "ok.html")...); code != exitOK {
		t.Fatalf("target run: exit = %d, stderr = %s", code, text)
	}
}
