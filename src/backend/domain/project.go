package domain

import "time"

// Project is the top-level container for workflows, data, and artifacts.
// On disk, it is a directory named <name>.refinery.
type Project struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Directory string `json:"directory"` // absolute path to <name>.refinery dir
	// Sample is the sample pack ID for projects installed from a sample.
	Sample    string    `json:"sample,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}
