package store

import (
	"encoding/json"
	"fmt"
	"time"

	"refinery/src/backend/domain"
)

// EnsureInputContract captures the first schema exactly once. Read the latest
// workflow inside a transaction so binding review cannot overwrite concurrent
// step/name edits or silently replace an already-established baseline.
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
	if len(wf.InputContracts) == 0 {
		if contract.ID == "" {
			return nil, fmt.Errorf("input contract ID is required")
		}
		wf.InputContracts = []domain.InputContract{contract}
		wf.Version++
		wf.UpdatedAt = time.Now()
		encoded, err := json.Marshal(wf)
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(`UPDATE workflows SET data = ?, version = ?, updated_at = ? WHERE id = ?`,
			string(encoded), wf.Version, wf.UpdatedAt.Format(time.RFC3339), workflowID); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &wf, nil
}
