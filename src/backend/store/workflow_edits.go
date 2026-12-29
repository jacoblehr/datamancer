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

// EditWorkflow applies a recipe edit to the latest saved workflow and bumps
// its revision number in the same transaction. A false result skips the write.
// The recipe file is published only once that transaction commits, so a failed
// update or commit changes neither. A crash between the two keeps the previous
// recipe, which reads use; the record's new remembered inputs are then unused.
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

// RecordPublication remembers the last published file without editing the recipe.
func (s *Store) RecordPublication(ctx context.Context, id string, publication domain.Publication) error {
	_, err := s.mutateWorkflow(ctx, id, false, func(wf *domain.Workflow) (bool, error) {
		wf.LastPublished = &publication
		return true, nil
	})
	return err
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
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

func (s *Store) mutateWorkflow(ctx context.Context, id string, versioned bool, edit func(*domain.Workflow) (bool, error)) (*domain.Workflow, error) {
	s.recipes.Lock()
	defer s.recipes.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	wf, err := scanWorkflow(tx.QueryRowContext(ctx, `SELECT data FROM workflows WHERE id = ?`, id), id)
	if err != nil {
		return nil, err
	}
	// The record as it is now, to put back if publishing the recipe fails.
	saved, err := scanWorkflow(tx.QueryRowContext(ctx, `SELECT data FROM workflows WHERE id = ?`, id), id)
	if err != nil {
		return nil, err
	}
	if err := s.applyRecipeFile(tx, wf); err != nil {
		return nil, err // edits apply to the file as it is now; fix it first
	}
	version, createdAt := wf.Version, wf.CreatedAt
	projectID, recipePath := wf.ProjectID, wf.RecipePath
	changed, err := edit(wf)
	if err != nil {
		return nil, err
	}
	if !changed {
		return wf, nil
	}
	wf.ID, wf.Version, wf.CreatedAt = id, version, createdAt
	wf.ProjectID, wf.RecipePath = projectID, recipePath
	if versioned {
		wf.Version++
	}
	wf.UpdatedAt = time.Now()
	var staged *stagedRecipe
	if versioned {
		if staged, err = s.stageRecipeFile(tx, wf); err != nil {
			return nil, err
		}
		defer staged.discard()
	}
	if err := updateWorkflow(ctx, tx, wf); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if err := staged.publish(); err != nil {
		// The request's context may be done; the record must still go back.
		if restoreErr := updateWorkflow(context.Background(), s.db, saved); restoreErr != nil {
			return nil, errors.Join(err, fmt.Errorf("restore workflow record: %w", restoreErr))
		}
		return nil, err
	}
	return wf, nil
}

type contextExecer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func updateWorkflow(ctx context.Context, q contextExecer, wf *domain.Workflow) error {
	data, err := json.Marshal(wf)
	if err != nil {
		return err
	}
	owner := sql.NullString{String: wf.ProjectID, Valid: wf.ProjectID != ""}
	_, err = q.ExecContext(ctx, `UPDATE workflows
		SET project_id = ?, name = ?, version = ?, data = ?, updated_at = ? WHERE id = ?`,
		owner, wf.Name, wf.Version, string(data), sortable(wf.UpdatedAt), wf.ID)
	return err
}

func scanWorkflow(row *sql.Row, id string) (*domain.Workflow, error) {
	var data string
	if err := row.Scan(&data); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("store: workflow %q %w", id, ErrNotFound)
		}
		return nil, err
	}
	var wf domain.Workflow
	if err := json.Unmarshal([]byte(data), &wf); err != nil {
		return nil, err
	}
	return &wf, nil
}
