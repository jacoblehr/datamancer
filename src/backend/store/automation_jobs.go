package store

import (
	"database/sql"
	"encoding/json"
	"errors"

	"datamancer/src/backend/domain"
)

func (s *Store) SaveAutomationJob(job *domain.AutomationJob) error {
	data, err := json.Marshal(job)
	if err != nil {
		return err
	}
	result, err := s.db.Exec(`INSERT INTO automation_jobs (id, workflow_id, state, updated_at, data)
		SELECT ?, id, ?, ?, ? FROM workflows WHERE id = ?
		ON CONFLICT(id) DO UPDATE SET state=excluded.state, updated_at=excluded.updated_at, data=excluded.data
		WHERE automation_jobs.workflow_id = excluded.workflow_id`,
		job.ID, job.State, sortable(job.UpdatedAt), string(data), job.WorkflowID)
	return requireWorkflowWrite(result, err, "inbox job", job.WorkflowID)
}

func (s *Store) GetAutomationJob(workflowID, id string) (*domain.AutomationJob, error) {
	var data string
	err := s.db.QueryRow(`SELECT data FROM automation_jobs WHERE id=? AND workflow_id=?`, id, workflowID).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var job domain.AutomationJob
	return &job, json.Unmarshal([]byte(data), &job)
}

func (s *Store) ListAutomationJobs(workflowID, state string, limit int) ([]domain.AutomationJob, error) {
	rows, err := s.db.Query(`SELECT data FROM automation_jobs WHERE workflow_id=? AND (?='' OR state=?)
		ORDER BY updated_at DESC, id LIMIT ?`, workflowID, state, state, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var jobs []domain.AutomationJob
	for rows.Next() {
		var data string
		var job domain.AutomationJob
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(data), &job); err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	return jobs, rows.Err()
}
