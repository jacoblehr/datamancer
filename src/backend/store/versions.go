package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"refinery/src/backend/domain"
)

// WorkflowVersion is one saved version of a workflow's recipe.
type WorkflowVersion struct {
	Version   int       `json:"version"`
	Name      string    `json:"name"`
	StepCount int       `json:"stepCount"`
	SavedAt   time.Time `json:"savedAt"`
}

// execer is satisfied by *sql.DB and *sql.Tx.
type execer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

// recordWorkflowVersion stores wf as its current version. Saves that do not
// bump the version (remembered inputs) overwrite the same row. UI state
// (selected inputs) is not part of a version.
func recordWorkflowVersion(db execer, wf *domain.Workflow) error {
	snapshot := *wf
	snapshot.SelectedInputs = nil
	data, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	_, err = db.Exec(`
		INSERT INTO workflow_versions (workflow_id, version, data, saved_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(workflow_id, version) DO UPDATE SET data=excluded.data, saved_at=excluded.saved_at`,
		wf.ID, wf.Version, string(data), sortable(wf.UpdatedAt))
	return err
}

// ListWorkflowVersions returns a workflow's saved versions, newest first.
func (s *Store) ListWorkflowVersions(workflowID string) ([]WorkflowVersion, error) {
	rows, err := s.db.Query(
		`SELECT version, data, saved_at FROM workflow_versions WHERE workflow_id = ? ORDER BY version DESC`, workflowID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]WorkflowVersion, 0)
	for rows.Next() {
		var (
			version     int
			data, saved string
		)
		if err := rows.Scan(&version, &data, &saved); err != nil {
			return nil, err
		}
		var wf domain.Workflow
		if err := json.Unmarshal([]byte(data), &wf); err != nil {
			return nil, err
		}
		savedAt, _ := time.Parse(timeLayout, saved)
		result = append(result, WorkflowVersion{Version: version, Name: wf.Name, StepCount: len(wf.Steps), SavedAt: savedAt})
	}
	return result, rows.Err()
}

// GetWorkflowVersion returns the workflow as it was saved at version.
func (s *Store) GetWorkflowVersion(workflowID string, version int) (*domain.Workflow, error) {
	var data string
	err := s.db.QueryRow(`SELECT data FROM workflow_versions WHERE workflow_id = ? AND version = ?`,
		workflowID, version).Scan(&data)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("store: workflow %q version %d %w", workflowID, version, ErrNotFound)
	}
	if err != nil {
		return nil, err
	}
	var wf domain.Workflow
	return &wf, json.Unmarshal([]byte(data), &wf)
}
