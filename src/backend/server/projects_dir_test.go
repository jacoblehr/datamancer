package server

import (
	"os"
	"testing"
)

// Tests never create project folders under the real ~/Refinery.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "refinery-projects-")
	if err != nil {
		panic(err)
	}
	os.Setenv("REFINERY_PROJECTS_DIR", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
