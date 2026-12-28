package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHelpAndUsageTouchNoDirectory(t *testing.T) {
	home := t.TempDir()
	dataDir := filepath.Join(home, "data")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("DATAMANCER_DATA_DIR", dataDir)

	cases := map[int][][]string{
		exitOK: {
			{"--help"}, {"-h"}, {"help"},
			{"serve", "--help"}, {"automate", "--help"}, {"automate", "-h"},
			{"restore", "--help"}, {"restore", "--verify", "--help"}, {"restore", "backup.tar.gz", "-h"},
			{"run", "--help"}, {"test", "--help"}, {"steps", "--help"}, {"inspect", "--help"},
			{"version"}, {"--version"}, {"version", "--help"},
		},
		exitUsage: {
			{}, {"--sidecar"}, {"bogus"}, {"serve", "extra"}, {"automate", "extra"},
			{"restore"}, {"restore", "--verfy"}, {"version", "extra"}, {"--version", "extra"},
		},
	}
	for want, invocations := range cases {
		for _, args := range invocations {
			if got := dispatch(args); got != want {
				t.Errorf("dispatch(%q) = %d, want %d", args, got, want)
			}
		}
	}
	entries, err := os.ReadDir(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("home was written to: %v", entries)
	}
}
