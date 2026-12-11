package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"refinery/src/backend/domain"
)

// SaveAutomation inserts or replaces a workflow's automation.
func (s *Store) SaveAutomation(a *domain.Automation) error {
	data, err := json.Marshal(a)
	if err != nil {
		return err
	}
	result, err := s.db.Exec(`
		INSERT INTO automations (workflow_id, data, updated_at)
		SELECT id, ?, ? FROM workflows WHERE id = ?
		ON CONFLICT(workflow_id) DO UPDATE SET data=excluded.data, updated_at=excluded.updated_at`,
		string(data), sortable(time.Now()), a.WorkflowID)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return fmt.Errorf("store: automation %q: workflow may have been deleted", a.WorkflowID)
	}
	return nil
}

// GetAutomation returns a workflow's automation, or nil if it has none.
func (s *Store) GetAutomation(workflowID string) (*domain.Automation, error) {
	var data string
	err := s.db.QueryRow(`SELECT data FROM automations WHERE workflow_id = ?`, workflowID).Scan(&data)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var a domain.Automation
	return &a, json.Unmarshal([]byte(data), &a)
}

// ListAutomations returns every automation.
func (s *Store) ListAutomations() ([]*domain.Automation, error) {
	rows, err := s.db.Query(`SELECT data FROM automations ORDER BY workflow_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []*domain.Automation
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var a domain.Automation
		if err := json.Unmarshal([]byte(data), &a); err != nil {
			return nil, err
		}
		result = append(result, &a)
	}
	return result, rows.Err()
}

// DeleteAutomation removes a workflow's automation.
func (s *Store) DeleteAutomation(workflowID string) error {
	_, err := s.db.Exec(`DELETE FROM automations WHERE workflow_id = ?`, workflowID)
	return err
}
