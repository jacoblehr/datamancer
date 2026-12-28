package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/workflow"

	"github.com/google/uuid"
)

// ExpandOutputTemplate fills date and input placeholders in an output path.
func ExpandOutputTemplate(path, input string, now time.Time) string {
	base := strings.TrimSuffix(filepath.Base(input), filepath.Ext(input))
	return strings.NewReplacer(
		"{yyyy-mm-dd}", now.Format("2006-01-02"),
		"{yyyy-mm}", now.Format("2006-01"),
		"{yyyy}", now.Format("2006"),
		"{mm}", now.Format("01"),
		"{dd}", now.Format("02"),
		"{input}", base,
	).Replace(path)
}

func (s *Server) runAutomationFile(ctx context.Context, a *domain.Automation, wf *domain.Workflow, job *domain.AutomationJob, now time.Time, review *reviewedInboxRun) domain.AutomationEvent {
	ev := job.Event
	fail := func(status, msg string) domain.AutomationEvent {
		ev.Status, ev.Message = status, msg
		return ev
	}
	run := &domain.Run{ID: uuid.NewString(), WorkflowID: wf.ID, Status: domain.RunStatusRunning, Phase: domain.RunPhaseParse, StartedAt: time.Now()}
	options := runOptions{failOnDrift: a.FailOnDrift}
	if review != nil {
		run.InputFiles, run.Binding, options.referenceBindings = review.files, review.primary, review.references
		options.snapshotsOnly = true
	} else {
		files, err := s.importInboxInputs(ctx, wf, job, now)
		if err != nil {
			return fail(domain.AutomationFailed, err.Error())
		}
		run.InputFiles = files
	}
	if err := s.store.SaveRun(run); err != nil {
		return fail(domain.AutomationFailed, err.Error())
	}
	ev.RunID, job.Event.RunID = run.ID, run.ID
	if err := s.store.SaveAutomationJob(job); err != nil {
		s.recordFailure(run, "could not record the inbox attempt before execution")
		return fail(domain.AutomationFailed, "record inbox attempt: "+err.Error())
	}
	// The app's scheduler gives inbox runs the same progress events and limits.
	err := s.submitRun(ctx, run, wf, options).Wait()
	switch {
	case IsBindingNotReady(err):
		return fail(domain.AutomationNeedsReview, "The input columns need a mapping decision. Review the inbox job to continue.")
	case IsCheckFailed(err):
		return fail("check_failed", err.Error())
	case errors.Is(err, ErrInputDrift):
		return fail("drift", "input drift detected; output not written")
	case err != nil:
		return fail(domain.AutomationFailed, err.Error())
	}
	if err := s.store.RememberPrimaryInput(wf.ID, run.InputFiles[primaryInputKey(wf)]); err != nil {
		log.Printf("automation %s: remember primary input: %v", wf.ID, err)
	}
	if err := s.publishInboxOutput(ctx, a, ev.Output, run); err != nil {
		return fail(domain.AutomationFailed, err.Error())
	}
	ev.Status = domain.AutomationSucceeded
	ev.Message = fmt.Sprintf("%d rows in → %d %s", run.Metrics.RowsIn, run.Metrics.RowsOut, run.OutputLabel())
	if len(run.Drift) > 0 {
		ev.Message += fmt.Sprintf(", %d drift warning(s)", len(run.Drift))
	}
	return ev
}

func (s *Server) importInboxInputs(ctx context.Context, wf *domain.Workflow, job *domain.AutomationJob, now time.Time) (map[string]string, error) {
	ds, err := s.importDataset(ctx, domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: job.Path}, wf.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("import: %w", err)
	}
	if !inboxFileReady(job, now) {
		return nil, errors.New("File changed during import; its new version will get a separate job.")
	}
	files := map[string]string{primaryInputKey(wf): ds.ID}
	for _, key := range slices.Sorted(maps.Keys(workflow.ReferencedInputs(wf))) {
		id := wf.SelectedInputs[key]
		if id == "" {
			return nil, fmt.Errorf("reference input %q has no dataset selected; choose one in the app", key)
		}
		files[key] = id
	}
	return files, nil
}

func (s *Server) publishInboxOutput(ctx context.Context, a *domain.Automation, out string, run *domain.Run) error {
	if out == "" || run.OutputDatasetID == "" {
		return nil
	}
	if err := validateOutputTemplate(a.OutputPath); err != nil {
		return err
	}
	dir := filepath.Dir(a.OutputPath)
	if filepath.Dir(out) != dir || !filepath.IsLocal(filepath.Base(out)) {
		return fmt.Errorf("expanded output must stay in the configured directory")
	}
	if err := validateInboxOutput(a.Folder, out); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("output: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return fmt.Errorf("output: %w", err)
	}
	out = filepath.Join(resolved, filepath.Base(out))
	if err := validateInboxOutput(a.Folder, out); err != nil {
		return err
	}
	if err := s.exportSnapshot(ctx, run.OutputDatasetID, domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: out}, true); err != nil {
		return fmt.Errorf("output: %w", err)
	}
	return nil
}
