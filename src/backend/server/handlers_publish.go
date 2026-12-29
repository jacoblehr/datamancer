package server

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/recipe"
	"datamancer/src/backend/store"
)

// Publish output is the run-scoped write of the latest run's recorded output.
// The generic POST /export stays a copy of any dataset.

type publishStatus string

const (
	publishNeverRun    publishStatus = "never_run"
	publishRunning     publishStatus = "running"
	publishRejected    publishStatus = "rejected"
	publishRunError    publishStatus = "failed"
	publishCancelled   publishStatus = "cancelled"
	publishStale       publishStatus = "stale"
	publishUnavailable publishStatus = "unavailable"
	publishUnknown     publishStatus = "unknown"
	publishReady       publishStatus = "ready"
	publishPublished   publishStatus = "published"
)

const (
	staleInput     = "The input changed."
	staleReference = "A referenced file changed."
	staleSteps     = "Steps changed."

	publishNotCurrent = "This run is no longer current. Run again."
)

type publishState struct {
	State         publishStatus       `json:"state"`
	Reason        string              `json:"reason,omitempty"`
	RunID         string              `json:"runId,omitempty"`
	RunStartedAt  *time.Time          `json:"runStartedAt,omitempty"`
	LastPublished *domain.Publication `json:"lastPublished,omitempty"`
}

// publishable reports whether the run's recorded output may be written.
func (p publishState) publishable() bool {
	return p.State == publishReady || p.State == publishPublished
}

// fileStamp identifies a file's content cheaply. It is empty when the file
// cannot be read.
func fileStamp(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d:%d", info.ModTime().UnixNano(), info.Size())
}

// inputStamps stamps the inputs given as file paths rather than dataset IDs.
func inputStamps(inputs map[string]string) map[string]string {
	stamps := make(map[string]string)
	for key, value := range inputs {
		if !isDatasetID(value) {
			stamps[key] = fileStamp(value)
		}
	}
	return stamps
}

// publishStateOf judges the workflow's latest run. selected holds the inputs
// the client shows. It can only add a reason to be out of date: the saved
// selection is judged too and is never overridden.
func (s *Server) publishStateOf(ctx context.Context, wf *domain.Workflow, selected map[string]string) (publishState, error) {
	out := publishState{State: publishNeverRun, LastPublished: wf.LastPublished}
	runs, err := s.store.ListRunPage(ctx, wf.ID, store.RunPage{Limit: 1})
	if err != nil || len(runs) == 0 {
		return out, err
	}
	run := runs[0]
	out.RunID, out.RunStartedAt = run.ID, &run.StartedAt
	switch run.Status {
	case domain.RunStatusPending, domain.RunStatusRunning:
		out.State = publishRunning
	case domain.RunStatusFailed:
		out.State = publishRunError
		if run.CheckFailure != nil {
			out.State = publishRejected
		}
	case domain.RunStatusCancelled:
		out.State = publishCancelled
	case domain.RunStatusSucceeded:
		out.State, out.Reason, err = s.succeededPublishState(wf, run, selected)
	default:
		out.State = publishUnknown
	}
	return out, err
}

func (s *Server) succeededPublishState(wf *domain.Workflow, run *domain.Run, selected map[string]string) (publishStatus, string, error) {
	p := run.Provenance
	if p == nil || p.RecipeSHA256 == "" {
		return publishUnknown, "", nil
	}
	reason, err := s.changedInput(wf, run, selected)
	if err != nil {
		return publishUnknown, "", err
	}
	if reason != "" {
		return publishStale, reason, nil
	}
	// A rename does not change what a run would produce.
	current := *wf
	current.Name = p.WorkflowName
	if recipe.Fingerprint(&current) != p.RecipeSHA256 {
		return publishStale, staleSteps, nil
	}
	if run.OutputDatasetID == "" {
		return publishUnavailable, "", nil
	}
	if _, err := s.dataset(run.OutputDatasetID); err != nil {
		return publishUnavailable, "", nil
	}
	if wf.LastPublished != nil && wf.LastPublished.RunID == run.ID {
		return publishPublished, "", nil
	}
	return publishReady, "", nil
}

// changedInput compares the run's inputs with the saved selection and with the
// client's: the primary first, then references.
func (s *Server) changedInput(wf *domain.Workflow, run *domain.Run, selected map[string]string) (string, error) {
	keys := slices.Sorted(maps.Keys(run.InputFiles))
	slices.SortStableFunc(keys, func(a, b string) int {
		_, aRef := run.ReferenceInputs[a]
		_, bRef := run.ReferenceInputs[b]
		switch {
		case aRef == bRef:
			return 0
		case bRef:
			return -1
		}
		return 1
	})
	for _, key := range keys {
		used, role, reason := run.InputFiles[key], domain.SelectedPrimaryInput, staleInput
		if _, ok := run.ReferenceInputs[key]; ok {
			role, reason = key, staleReference
		}
		for _, chosen := range []string{wf.SelectedInputs[role], selected[role]} {
			if chosen == "" || chosen == used {
				continue
			}
			// A deleted selection is ignored, as the app ignores it.
			_, err := s.store.GetDataset(chosen)
			if err == nil {
				return reason, nil
			}
			if !errors.Is(err, store.ErrDatasetNotFound) {
				return "", err
			}
		}
		if isDatasetID(used) {
			if _, err := s.store.GetDataset(used); errors.Is(err, store.ErrDatasetNotFound) {
				return reason, nil
			} else if err != nil {
				return "", err
			}
		} else if stamp := fileStamp(used); stamp == "" || stamp != run.Provenance.InputStamps[key] {
			return reason, nil
		}
	}
	return "", nil
}

func (s *Server) handlePublishState(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Inputs map[string]string `json:"inputs"`
	}
	if err := readBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	wf, err := s.store.GetWorkflow(r.PathValue("id"))
	if err != nil {
		s.writeErr(w, err)
		return
	}
	state, err := s.publishStateOf(r.Context(), wf, req.Inputs)
	if err != nil {
		s.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

type publishRequest struct {
	RunID      string `json:"runId"`
	OutputPath string `json:"outputPath"`
	// Replace records that the user confirmed overwriting OutputPath.
	Replace bool              `json:"replace"`
	Inputs  map[string]string `json:"inputs"`
}

// publishFailure is a write that did not happen: a message for people and the
// raw reason.
type publishFailure struct {
	Message string `json:"message"`
	Detail  string `json:"detail"`
}

type publishResponse struct {
	publishState
	Failure *publishFailure `json:"failure,omitempty"`
}

var errPublishNotCurrent = errors.New(publishNotCurrent)

// checkPublishable refuses every run but the workflow's latest, passing and
// current one.
func (s *Server) checkPublishable(ctx context.Context, workflowID string, req publishRequest) (publishState, *domain.Run, error) {
	wf, err := s.store.GetWorkflow(workflowID)
	if err != nil {
		return publishState{}, nil, err
	}
	state, err := s.publishStateOf(ctx, wf, req.Inputs)
	if err != nil {
		return state, nil, err
	}
	if !state.publishable() || state.RunID != req.RunID {
		return state, nil, errPublishNotCurrent
	}
	run, err := s.store.GetRunContext(ctx, req.RunID)
	return state, run, err
}

func (s *Server) handlePublish(w http.ResponseWriter, r *http.Request) {
	var req publishRequest
	if err := readBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	switch ext := strings.ToLower(filepath.Ext(req.OutputPath)); {
	case !filepath.IsAbs(req.OutputPath):
		writeError(w, http.StatusBadRequest, "outputPath must be an absolute file path")
		return
	// The snapshot guard reads ".." in the text, while the write follows a
	// symlink first. Refuse rather than rewrite what the user confirmed.
	case slices.Contains(strings.Split(filepath.ToSlash(req.OutputPath), "/"), ".."):
		writeError(w, http.StatusBadRequest, "The destination path cannot contain “..”. Choose the folder directly.")
		return
	case ext != ".csv" && ext != ".xlsx" && ext != ".parquet":
		writeError(w, http.StatusBadRequest, "publish to a .csv, .xlsx or .parquet file")
		return
	}
	if !s.publishing.TryLock() {
		writeError(w, http.StatusConflict, "Another publish is still in progress.")
		return
	}
	defer s.publishing.Unlock()
	workflowID := r.PathValue("id")
	ctx, release, err := s.startWorkflowWork(r.Context(), r.Context(), workflowID)
	if err != nil {
		s.writeErr(w, err)
		return
	}
	defer release()

	_, run, err := s.checkPublishable(ctx, workflowID, req)
	if errors.Is(err, errPublishNotCurrent) {
		writeError(w, http.StatusConflict, publishNotCurrent)
		return
	}
	if err != nil {
		s.writeErr(w, err)
		return
	}
	_, statErr := os.Lstat(req.OutputPath)
	existed := statErr == nil
	if existed && !req.Replace {
		writeError(w, http.StatusConflict, "A file already exists there. Confirm that it should be replaced.")
		return
	}
	target := domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: req.OutputPath}
	// Rendering takes time: check again just before the file is replaced.
	writeErr := s.exportSnapshot(ctx, run.OutputDatasetID, target, !req.Replace, func() error {
		_, _, err := s.checkPublishable(ctx, workflowID, req)
		return err
	})
	if errors.Is(writeErr, errPublishNotCurrent) {
		writeError(w, http.StatusConflict, publishNotCurrent)
		return
	}
	var failure *publishFailure
	if writeErr != nil {
		failure = &publishFailure{Message: "Couldn’t publish. The previous file is unchanged.", Detail: writeErr.Error()}
		if !existed {
			failure.Message = "Couldn’t publish. No file was written."
		}
	}
	// The file may already be in place, so record it even if the caller left.
	recordCtx := context.WithoutCancel(ctx)
	if failure == nil {
		publication := domain.Publication{RunID: run.ID, Path: req.OutputPath, Time: time.Now()}
		if err := s.store.RecordPublication(recordCtx, workflowID, publication); err != nil {
			failure = &publishFailure{Message: "The file was written, but Datamancer couldn’t record it.", Detail: err.Error()}
		}
	}
	wf, err := s.store.GetWorkflow(workflowID)
	if err != nil {
		s.writeErr(w, err)
		return
	}
	state, err := s.publishStateOf(recordCtx, wf, req.Inputs)
	if err != nil {
		s.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, publishResponse{publishState: state, Failure: failure})
}
