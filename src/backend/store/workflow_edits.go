package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"datamancer/src/backend/domain"
)

// ErrWorkflowNotFound is the ErrNotFound of workflow lookups.
var ErrWorkflowNotFound = ErrNotFound

// EditWorkflow applies a recipe edit to the latest saved workflow and bumps
// its revision number in the same transaction. A false result skips the write.
// edit must only work on the supplied record: calling the store from inside it
// would wait for the SQLite connection held by this transaction.
func (s *Store) EditWorkflow(ctx context.Context, id string, edit func(*domain.Workflow) (bool, error)) (*domain.Workflow, error) {
	return s.mutateWorkflow(ctx, id, true, edit)
}

// SelectWorkflowInputs replaces the remembered input selection without editing the recipe.
func (s *Store) SelectWorkflowInputs(ctx context.Context, id string, inputs map[string]string) (*domain.Workflow, error) {
	return s.mutateWorkflow(ctx, id, false, func(wf *domain.Workflow) (bool, error) {
		wf.SelectedInputs = inputs
		return true, nil
	})
}

// RememberPrimaryInput updates only the primary selection, leaving reference
// selections and the recipe intact. A workflow deleted during a run stays deleted.
func (s *Store) RememberPrimaryInput(id, datasetID string) error {
	_, err := s.mutateWorkflow(context.Background(), id, false, func(wf *domain.Workflow) (bool, error) {
		if wf.SelectedInputs == nil {
			wf.SelectedInputs = make(map[string]string)
		}
		wf.SelectedInputs[domain.SelectedPrimaryInput] = datasetID
		return true, nil
	})
	if errors.Is(err, ErrWorkflowNotFound) {
		return nil
	}
	return err
}

func (s *Store) mutateWorkflow(ctx context.Context, id string, versioned bool, edit func(*domain.Workflow) (bool, error)) (*domain.Workflow, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	wf, err := scanWorkflow(tx.QueryRowContext(ctx, `SELECT data FROM workflows WHERE id = ?`, id), id)
	if err != nil {
		return nil, err
	}
	if err := applyRecipeFile(wf); err != nil {
		return nil, err // edits apply to the file as it is now; fix it first
	}
	version, createdAt := wf.Version, wf.CreatedAt
	changed, err := edit(wf)
	if err != nil {
		return nil, err
	}
	if !changed {
		return wf, nil
	}
	wf.ID, wf.Version, wf.CreatedAt = id, version, createdAt
	if versioned {
		wf.Version++
	}
	wf.UpdatedAt = time.Now()
	if versioned {
		if err := writeRecipeFile(wf); err != nil {
			return nil, err
		}
	}
	data, err := json.Marshal(wf)
	if err != nil {
		return nil, err
	}
	projectID := sql.NullString{String: wf.ProjectID, Valid: wf.ProjectID != ""}
	if _, err := tx.ExecContext(ctx, `UPDATE workflows
		SET project_id = ?, name = ?, version = ?, data = ?, updated_at = ? WHERE id = ?`,
		projectID, wf.Name, wf.Version, string(data), sortable(wf.UpdatedAt), id); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return wf, nil
}

func scanWorkflow(row *sql.Row, id string) (*domain.Workflow, error) {
	var data string
	if err := row.Scan(&data); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("store: workflow %q %w", id, ErrWorkflowNotFound)
		}
		return nil, err
	}
	var wf domain.Workflow
	if err := json.Unmarshal([]byte(data), &wf); err != nil {
		return nil, err
	}
	return &wf, nil
}
