package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"datamancer/src/backend/domain"
)

func TestRunCommandSQLiteTargetPreservesTableOnDrift(t *testing.T) {
	dir := t.TempDir()
	write := func(name, contents string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	dest := filepath.Join(dir, "clean.db")
	config, err := json.Marshal(domain.DatasetSource{Type: domain.DatasetSourceSQLite, FilePath: dest, Table: "contacts"})
	if err != nil {
		t.Fatal(err)
	}
	args := []string{
		"--recipe", write("contacts.yaml", "version: workflow.v1\nname: Contacts\nsteps: [{id: trim, type: transform, column: name, op: trim}]\n"),
		"--target-file", write("target.json", string(config)), "--data-dir", filepath.Join(dir, "state"), "--fail-on-drift",
	}
	if got := runCommand(append(args, "--input", write("first.csv", "name\n Ada \n"))); got != exitOK {
		t.Fatalf("first run exited %d", got)
	}
	if got := runCommand(append(args, "--input", write("second.csv", "name\n Bob \n Cy \n Di \n"))); got != exitDrift {
		t.Fatalf("drift run exited %d", got)
	}
	db, err := sql.Open("sqlite", dest)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var count int
	var name string
	if err := db.QueryRow("SELECT count(*), min(name) FROM contacts").Scan(&count, &name); err != nil || count != 1 || name != "Ada" {
		t.Fatalf("output table: %d rows, min name %q, err %v", count, name, err)
	}
}
