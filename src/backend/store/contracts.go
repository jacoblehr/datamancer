package store

import (
	"context"
	"fmt"
	"slices"

	"datamancer/src/backend/domain"
)

// EnsureInputContract captures an input's schema once. Adding an already
// captured contract is a no-op, including for recipe version history.
func (s *Store) EnsureInputContract(workflowID string, contract domain.InputContract) (*domain.Workflow, error) {
	return s.EditWorkflow(context.Background(), workflowID, func(wf *domain.Workflow) (bool, error) {
		if slices.ContainsFunc(wf.InputContracts, func(c domain.InputContract) bool { return c.ID == contract.ID }) {
			return false, nil
		}
		if contract.ID == "" {
			return false, fmt.Errorf("input contract ID is required")
		}
		wf.InputContracts = append(wf.InputContracts, contract)
		return true, nil
	})
}
