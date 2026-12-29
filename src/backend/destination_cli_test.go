package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"datamancer/src/backend/backup"
)

// A headless run keeps its own data folder, and must still not write over the
// desktop app's.
func TestRunCommandRefusesTheDesktopDataFolder(t *testing.T) {
	dir := t.TempDir()
	app := filepath.Join(dir, "app")
	if err := os.Mkdir(app, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DATAMANCER_DATA_DIR", app)
	db := filepath.Join(app, backup.DatabaseName)
	write := func(name, body string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	if err := os.WriteFile(db, []byte("app database"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.csv")
	if err := os.Link(db, link); err != nil {
		t.Fatal(err)
	}
	input := write("in.csv", "id\n1\n")
	recipe := write("r.yaml", "version: workflow.v1\nname: n\ninputs:\n  - id: main\nsteps: []\n")
	target := write("target.json", `{"type":"sqlite","table":"datasets","filePath":`+quoted(db)+`}`)
	for _, destination := range [][]string{
		{"--target-file", target},
		{"--out", link},
		{"--out", filepath.Join(app, "out.csv")},
		{"--out", filepath.Join(dir, "out.csv"), "--report", filepath.Join(app, "report.html")},
	} {
		args := append([]string{"--recipe", recipe, "--input", input, "--data-dir", filepath.Join(dir, "cli")}, destination...)
		if code := runCommand(args); code != exitUsage {
			t.Errorf("%v: exit %d, want %d", destination, code, exitUsage)
		}
	}
	if got, err := os.ReadFile(db); err != nil || string(got) != "app database" {
		t.Fatalf("app database = %q, %v", got, err)
	}
}

func quoted(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
