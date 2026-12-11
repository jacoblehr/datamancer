package store

import (
	"encoding/json"
	"fmt"
	"time"

	"refinery/src/backend/domain"
)

// EnsureInputContract captures an input's schema exactly once: it is added
// only if the workflow has no contract with the same ID (callers decide
// whether a new input is allowed). Read the latest workflow inside a
// transaction so binding review cannot overwrite concurrent step/name edits
// or silently replace an already-established baseline.
func (s *Store) EnsureInputContract(workflowID string, contract domain.InputContract) (*domain.Workflow, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var data string
	if err := tx.QueryRow(`SELECT data FROM workflows WHERE id = ?`, workflowID).Scan(&data); err != nil {
		return nil, err
	}
	var wf domain.Workflow
	if err := json.Unmarshal([]byte(data), &wf); err != nil {
		return nil, err
	}
	exists := false
	for _, existing := range wf.InputContracts {
		exists = exists || existing.ID == contract.ID
	}
	if !exists {
		if contract.ID == "" {
			return nil, fmt.Errorf("input contract ID is required")
		}
		wf.InputContracts = append(wf.InputContracts, contract)
		wf.Version++
		wf.UpdatedAt = time.Now()
		encoded, err := json.Marshal(wf)
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(`UPDATE workflows SET data = ?, version = ?, updated_at = ? WHERE id = ?`,
			string(encoded), wf.Version, sortable(wf.UpdatedAt), workflowID); err != nil {
			return nil, err
		}
		if err := recordWorkflowVersion(tx, &wf); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &wf, nil
}
