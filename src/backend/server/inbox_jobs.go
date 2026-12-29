package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"

	"datamancer/src/backend/automation"
	"datamancer/src/backend/binding"
	"datamancer/src/backend/domain"

	"github.com/google/uuid"
)

const defaultInboxJobTimeLimit = 2 * time.Minute

var errInboxJobTimeLimit = errors.New("inbox job exceeded its per-job execution limit")

// An approval is scoped to the attempt and captured input versions the user saw.
type inboxApproval struct {
	RunID       string                            `json:"runId"`
	Mappings    map[string][]domain.ColumnMapping `json:"mappings"`
	SaveAliases bool                              `json:"saveAliases"`
}

type reviewedInboxRun struct {
	files      map[string]string
	primary    *domain.InputBinding
	references map[string]domain.InputBinding
}

func inboxJobID(workflowID, path, key string) string {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte(workflowID+"\x00"+path+"\x00"+key)).String()
}

// Call under the workflow's inbox lock: a running record means a preceding process or
// attempt stopped before saving its outcome. Never guess whether it published.
func (s *Server) recoverInboxJobs(workflowID string, now time.Time) error {
	jobs, err := s.store.ListAutomationJobs(workflowID, domain.AutomationRunning, -1)
	if err != nil {
		return err
	}
	for _, job := range jobs {
		job.State, job.UpdatedAt = domain.AutomationInterrupted, now
		job.Event.At, job.Event.Status = now, job.State
		job.Event.Message = "Interrupted before the outcome was saved. Check the output, then retry explicitly."
		if err := s.store.SaveAutomationJob(&job); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) observeInboxJobs(a *domain.Automation, files []automation.File, now time.Time) ([]*domain.AutomationJob, error) {
	seen := make(map[string]bool, len(files))
	var ready []*domain.AutomationJob
	for _, file := range files {
		if a.Baseline[file.Path] == file.Key {
			continue
		}
		id := inboxJobID(a.WorkflowID, file.Path, file.Key)
		seen[id] = true
		job, err := s.store.GetAutomationJob(a.WorkflowID, id)
		if err != nil {
			return nil, err
		}
		if job == nil {
			job = &domain.AutomationJob{ID: id, WorkflowID: a.WorkflowID, Path: file.Path, FileKey: file.Key,
				State: domain.AutomationQueued, UpdatedAt: now,
				Event: domain.AutomationEvent{At: now, File: filepath.Base(file.Path), Status: domain.AutomationQueued, Message: "Waiting for the file to settle or the next scheduled check."}}
			if err := s.store.SaveAutomationJob(job); err != nil {
				return nil, err
			}
		}
		if job.State == domain.AutomationQueued && now.Sub(file.ModTime) >= automationSettle {
			ready = append(ready, job)
		}
	}
	queued, err := s.store.ListAutomationJobs(a.WorkflowID, domain.AutomationQueued, -1)
	if err != nil {
		return nil, err
	}
	for _, job := range queued {
		if !seen[job.ID] {
			job.State, job.UpdatedAt = domain.AutomationFailed, now
			job.Event.At, job.Event.Status = now, job.State
			job.Event.Message = "File disappeared, changed version, or no longer matches the inbox settings."
			if err := s.store.SaveAutomationJob(&job); err != nil {
				return nil, err
			}
		}
	}
	return ready, nil
}

func inboxFileReady(job *domain.AutomationJob, now time.Time) bool {
	info, err := os.Lstat(job.Path)
	return err == nil && info.Mode().IsRegular() && now.Sub(info.ModTime()) >= automationSettle &&
		job.FileKey == automation.FileVersionKey(info)
}

func (s *Server) attemptInboxJob(parent context.Context, a *domain.Automation, wf *domain.Workflow, job *domain.AutomationJob, now time.Time, review *reviewedInboxRun) (domain.AutomationEvent, error) {
	job.State, job.UpdatedAt = domain.AutomationRunning, now
	job.Attempts++
	job.Event = domain.AutomationEvent{At: now, File: filepath.Base(job.Path), Status: job.State}
	if a.OutputPath != "" {
		job.Event.Output = ExpandOutputTemplate(a.OutputPath, job.Path, now)
	}
	if err := s.store.SaveAutomationJob(job); err != nil {
		return domain.AutomationEvent{}, err
	}
	ev := job.Event
	var ended error // why a phase's context ended, if one did
	if parent.Err() != nil {
		ended = context.Cause(parent)
	} else if inboxFileReady(job, now) {
		ev, ended = s.runAutomationFile(parent, a, wf, job, now, review)
	} else {
		ev.Status, ev.Message = domain.AutomationFailed, "File changed or disappeared before import; check the inbox."
	}
	if ended != nil && ev.Status != domain.AutomationSucceeded {
		ev.Status, ev.Message = domain.AutomationInterrupted, "Attempt interrupted. Check the output before retrying."
		if errors.Is(ended, errInboxJobTimeLimit) {
			// Without a run ID the limit ended the import, before any output.
			next := "Check the output before retrying."
			if ev.RunID == "" {
				next = "Reading the file took too long; no output was written."
			}
			ev.Message = fmt.Sprintf("%s (%s). %s", errInboxJobTimeLimit, s.inboxJobTimeLimit, next)
		}
	}
	job.State = ev.Status
	if ev.Status == "check_failed" || ev.Status == "drift" {
		job.State = domain.AutomationFailed
	}
	job.Event = ev
	return ev, s.store.SaveAutomationJob(job)
}

func (s *Server) prepareRetryInboxJob(w http.ResponseWriter, r *http.Request) func(context.Context) {
	var approval inboxApproval
	if err := readBody(w, r, &approval); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid inbox approval")
		return nil
	}
	id := r.PathValue("id")
	a, err := s.store.GetAutomation(id)
	if err != nil {
		s.internalError(w, err)
		return nil
	}
	if a == nil {
		writeError(w, http.StatusNotFound, "this workflow has no inbox")
		return nil
	}
	now := time.Now()
	if err := s.recoverInboxJobs(id, now); err != nil {
		s.internalError(w, err)
		return nil
	}
	job, err := s.store.GetAutomationJob(id, r.PathValue("jobId"))
	if err != nil {
		s.internalError(w, err)
		return nil
	}
	if job == nil {
		writeError(w, http.StatusNotFound, "inbox job not found")
		return nil
	}
	if err := validateInboxRetry(a, job, approval, now); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return nil
	}
	wf, err := s.store.GetWorkflow(id)
	if err != nil {
		s.internalError(w, err)
		return nil
	}
	var review *reviewedInboxRun
	if len(approval.Mappings) != 0 {
		review, err = s.reviewInboxRun(r.Context(), wf, approval)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return nil
		}
	}
	return func(ctx context.Context) {
		ev, err := s.attemptInboxJob(ctx, a, wf, job, now, review)
		if err != nil {
			ev = domain.AutomationEvent{At: now, File: filepath.Base(job.Path), Status: domain.AutomationFailed, Message: "cannot save inbox job: " + err.Error()}
		}
		s.recordAutomation(a, wf, ev)
	}
}

func validateInboxRetry(a *domain.Automation, job *domain.AutomationJob, approval inboxApproval, now time.Time) error {
	switch job.State {
	case domain.AutomationFailed, domain.AutomationNeedsReview, domain.AutomationInterrupted, domain.AutomationSucceeded:
	default:
		return errors.New("this job has not completed an attempt")
	}
	matches, err := automation.MatchPattern(a.Pattern, filepath.Base(job.Path))
	if err != nil || !matches || a.Folder != filepath.Dir(job.Path) || !inboxFileReady(job, now) {
		return errors.New("the original file version is not ready in this inbox; submit the new version as a separate job")
	}
	if len(approval.Mappings) != 0 && (job.State != domain.AutomationNeedsReview || approval.RunID != job.Event.RunID) {
		return errors.New("this review is stale; reload the inbox job")
	}
	return nil
}

func (s *Server) reviewInboxRun(ctx context.Context, wf *domain.Workflow, approval inboxApproval) (*reviewedInboxRun, error) {
	prior, err := s.store.GetRun(approval.RunID)
	if err != nil || prior.WorkflowID != wf.ID {
		return nil, fmt.Errorf("previous run is not available")
	}
	// Load captured datasets before the edit takes the SQLite connection.
	datasets := make(map[string]*domain.Dataset, len(approval.Mappings))
	for key := range approval.Mappings {
		if id := prior.InputFiles[key]; id != "" {
			if ds, err := s.store.GetDataset(id); err == nil {
				datasets[key] = ds
			}
		}
	}
	if !approval.SaveAliases {
		review, _, err := s.resolveInboxReview(wf, prior, approval, datasets)
		return review, err
	}
	var review *reviewedInboxRun
	updated, err := s.store.EditWorkflow(ctx, wf.ID, func(latest *domain.Workflow) (bool, error) {
		var changed bool
		var err error
		review, changed, err = s.resolveInboxReview(latest, prior, approval, datasets)
		return changed, err
	})
	if err != nil {
		return nil, err
	}
	*wf = *updated
	return review, nil
}

func (s *Server) resolveInboxReview(wf *domain.Workflow, prior *domain.Run, approval inboxApproval, datasets map[string]*domain.Dataset) (*reviewedInboxRun, bool, error) {
	primary, keys, err := runInputKeys(prior, wf)
	if err != nil {
		return nil, false, err
	}
	review := &reviewedInboxRun{files: prior.InputFiles, references: make(map[string]domain.InputBinding)}
	changed := false
	for key, mappings := range approval.Mappings {
		if key != primary && !slices.Contains(keys, key) {
			return nil, false, fmt.Errorf("input %q is not in the current workflow", key)
		}
		var priorBinding *domain.InputBinding
		if key == primary {
			priorBinding = prior.Binding
		} else if ref := prior.ReferenceInputs[key]; ref != nil {
			priorBinding = &ref.Binding
		}
		if priorBinding == nil || priorBinding.DatasetID != prior.InputFiles[key] {
			return nil, false, fmt.Errorf("input %q has no captured mapping", key)
		}
		ds := datasets[key]
		if ds == nil {
			return nil, false, fmt.Errorf("captured input %q is unavailable", key)
		}
		idx := slices.IndexFunc(wf.InputContracts, func(c domain.InputContract) bool { return c.ID == key })
		if idx < 0 {
			return nil, false, fmt.Errorf("input contract %q changed", key)
		}
		contract := &wf.InputContracts[idx]
		// The run judges a missing column the same way (prepareRunInputs).
		var uses binding.Uses
		if key == primary {
			uses = s.primaryColumnUses(wf, nil)
		}
		resolved := binding.ReviewUses(*contract, ds, mappings, uses)
		if resolved.Status != domain.BindingStatusReady {
			return nil, false, fmt.Errorf("input %q: %v", key, resolved.Problems)
		}
		if key == primary {
			review.primary = &resolved
		} else {
			review.references[key] = resolved
		}
		if approval.SaveAliases {
			changed = addInboxAliases(contract, resolved) || changed
			if err := binding.ValidateContract(*contract); err != nil {
				return nil, false, err
			}
		}
	}
	// Preserve earlier explicit mappings when a different input still needs review.
	if review.primary == nil && prior.Binding != nil && prior.Binding.Status == domain.BindingStatusReady {
		review.primary = prior.Binding
	}
	for key, ref := range prior.ReferenceInputs {
		if _, exists := review.references[key]; !exists && ref != nil && ref.Binding.Status == domain.BindingStatusReady {
			review.references[key] = ref.Binding
		}
	}
	return review, changed, nil
}

func addInboxAliases(contract *domain.InputContract, resolved domain.InputBinding) bool {
	changed := false
	for _, mapping := range resolved.ColumnMappings {
		if mapping.Missing || mapping.ActualName == "" || mapping.ActualName == mapping.ExpectedName {
			continue
		}
		for i := range contract.Schema {
			col := &contract.Schema[i]
			if col.Name == mapping.ExpectedName && !slices.Contains(col.Aliases, mapping.ActualName) {
				col.Aliases = append(col.Aliases, mapping.ActualName)
				changed = true
			}
		}
	}
	return changed
}
