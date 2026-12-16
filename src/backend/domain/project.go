package domain

import (
	"path/filepath"
	"time"
)

// Project is a folder. Its root holds workflows/, one recipe file per
// workflow, and datasets/, where the user keeps the project's data files.
// Datamancer's own snapshots and run records stay in its data directory.
type Project struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Directory string `json:"directory"` // absolute path of the project root
	// Sample is the sample pack ID for projects installed from a sample.
	Sample    string    `json:"sample,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// WorkflowsDir is where the project's recipe files live.
func (p *Project) WorkflowsDir() string { return filepath.Join(p.Directory, "workflows") }

// DatasetsDir is where the project's data files live.
func (p *Project) DatasetsDir() string { return filepath.Join(p.Directory, "datasets") }
