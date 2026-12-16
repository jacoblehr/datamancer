package server

import (
	"os"
	"testing"
)

// Tests never create project folders under the real ~/Datamancer.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "datamancer-projects-")
	if err != nil {
		panic(err)
	}
	os.Setenv("DATAMANCER_PROJECTS_DIR", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
