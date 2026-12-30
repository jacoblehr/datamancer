package domain

import "time"

// Automation runs a workflow on each new file that arrives in a folder.
// It runs while the backend is running (the desktop app is open); for
// unattended machines use the headless runner with the OS scheduler.
type Automation struct {
	WorkflowID string `json:"workflowId"`
	Enabled    bool   `json:"enabled"`
	// Folder is the inbox; Pattern selects files in it (glob, with one
	// {a,b} alternation; default: every importable file type).
	Folder  string `json:"folder"`
	Pattern string `json:"pattern,omitempty"`
	// OutputPath, if set, receives each successful run's output. Accepts
	// {yyyy-mm}, {yyyy-mm-dd}, {yyyy}, {mm}, {dd} and {input}.
	OutputPath string `json:"outputPath,omitempty"`
	// FailOnDrift rejects drifting inputs before export, like the CLI flag.
	FailOnDrift bool `json:"failOnDrift,omitempty"`

	// Baseline maps each file already in the inbox when it was configured
	// (path) to its version key. Those versions are skipped unless the user
	// asked to run existing files; a replaced file runs. Jobs track the rest.
	Baseline  map[string]string `json:"baseline,omitempty"`
	LastCheck time.Time         `json:"lastCheck"`
	// History lists recent automated runs, newest first.
	History []AutomationEvent `json:"history,omitempty"`
}

// AutomationEvent is one automated attempt.
type AutomationEvent struct {
	At     time.Time `json:"at"`
	File   string    `json:"file,omitempty"`
	RunID  string    `json:"runId,omitempty"`
	Status string    `json:"status"` // succeeded, failed, needs_review, drift, check_failed, skipped
	// Message explains a failure or what was written.
	Message string `json:"message,omitempty"`
	Output  string `json:"output,omitempty"`
	// LeftOut names the columns the file lacked and the run went on without.
	LeftOut []string `json:"leftOut,omitempty"`
	// FilledEmpty names the columns the file lacked and the run filled with
	// empty values.
	FilledEmpty []string `json:"filledEmpty,omitempty"`
}

// AutomationJob records one observed version of an inbox file independently
// of the bounded activity log. An interrupted attempt never retries implicitly.
type AutomationJob struct {
	ID         string          `json:"id"`
	WorkflowID string          `json:"workflowId"`
	Path       string          `json:"path"`
	FileKey    string          `json:"fileKey"`
	State      string          `json:"state"`
	Attempts   int             `json:"attempts"`
	UpdatedAt  time.Time       `json:"updatedAt"`
	Event      AutomationEvent `json:"event"`
}

const (
	AutomationQueued      = "queued"
	AutomationRunning     = "running"
	AutomationInterrupted = "interrupted"
	AutomationSucceeded   = "succeeded"
	AutomationNeedsReview = "needs_review"
	AutomationFailed      = "failed"
)

// AutomationHistoryLimit bounds Automation.History.
const AutomationHistoryLimit = 20
