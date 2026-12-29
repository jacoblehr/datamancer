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

// runAutomationFile imports, runs and publishes one file. ended is non-nil when
// a phase was cut off by cancellation or by the job time limit.
//
// The limit applies to each file, not the batch. The import has its own; the
// run and its export share one that starts when the run gets the scheduler's
// slot, so time queued behind other runs is never charged to the file. That
// wait ends with ctx, and every run holding the slot is itself time limited.
func (s *Server) runAutomationFile(ctx context.Context, a *domain.Automation, wf *domain.Workflow, job *domain.AutomationJob, now time.Time, review *reviewedInboxRun) (ev domain.AutomationEvent, ended error) {
	ev = job.Event
	fail := func(status, msg string) (domain.AutomationEvent, error) {
		ev.Status, ev.Message = status, msg
		return ev, ended
	}
	run := &domain.Run{ID: uuid.NewString(), WorkflowID: wf.ID, Status: domain.RunStatusRunning, Phase: domain.RunPhaseParse, StartedAt: time.Now()}
	options := runOptions{failOnDrift: a.FailOnDrift}
	if review != nil {
		run.InputFiles, run.Binding, options.referenceBindings = review.files, review.primary, review.references
		options.snapshotsOnly = true
	} else {
		importCtx, cancel := context.WithTimeoutCause(ctx, s.inboxJobTimeLimit, errInboxJobTimeLimit)
		files, err := s.importInboxInputs(importCtx, wf, job, now)
		if err != nil && importCtx.Err() != nil {
			ended = context.Cause(importCtx)
		}
		cancel()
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
	var deadline time.Time
	err := s.sched.Submit(ctx, run.ID, func(slotCtx context.Context) error {
		deadline = time.Now().Add(s.inboxJobTimeLimit)
		runCtx, cancel := context.WithDeadlineCause(slotCtx, deadline, errInboxJobTimeLimit)
		defer cancel()
		err := s.executeRunWithOptions(runCtx, run, wf, options)
		if err != nil && runCtx.Err() != nil {
			ended = context.Cause(runCtx)
			return runCtx.Err()
		}
		return err
	}).Wait()
	// Set for held-back runs too: drift counts a left-out column.
	ev.LeftOut, ev.FilledEmpty = run.ColumnsLeftOut(), run.ColumnsFilledEmpty()
	switch {
	case IsBindingNotReady(err):
		return fail(domain.AutomationNeedsReview, inboxReviewMessage(run))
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
	publishCtx, cancel := context.WithDeadlineCause(ctx, deadline, errInboxJobTimeLimit)
	defer cancel()
	if err := s.publishInboxOutput(publishCtx, a, ev.Output, run); err != nil {
		if publishCtx.Err() != nil {
			ended = context.Cause(publishCtx)
		}
		return fail(domain.AutomationFailed, err.Error())
	}
	ev.Status = domain.AutomationSucceeded
	ev.Message = fmt.Sprintf("%d rows in → %d %s", run.Metrics.RowsIn, run.Metrics.RowsOut, run.OutputLabel())
	if len(run.Drift) > 0 {
		ev.Message += fmt.Sprintf(", %d drift warning(s)", len(run.Drift))
	}
	return ev, nil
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
	if err := s.exportSnapshot(ctx, run.OutputDatasetID, domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: out}, true, nil); err != nil {
		return fmt.Errorf("output: %w", err)
	}
	return nil
}

// inboxReviewMessage says in plain words why a watched file waits for review.
// The run keeps the full technical text.
func inboxReviewMessage(run *domain.Run) string {
	bindings := []*domain.InputBinding{run.Binding}
	for _, key := range slices.Sorted(maps.Keys(run.ReferenceInputs)) {
		bindings = append(bindings, &run.ReferenceInputs[key].Binding)
	}
	for _, binding := range bindings {
		if binding == nil || binding.Status != domain.BindingStatusBlocked {
			continue
		}
		var missing []string
		for _, mapping := range binding.ColumnMappings {
			prefix := fmt.Sprintf("required column %q is not mapped", mapping.ExpectedName)
			if mapping.Missing && slices.ContainsFunc(binding.Problems, func(p string) bool { return strings.HasPrefix(p, prefix) }) {
				missing = append(missing, mapping.ExpectedName)
			}
		}
		if len(missing) == 1 {
			return fmt.Sprintf("“%s” is not in this file. Review the inbox job to continue.", missing[0])
		}
		if len(missing) > 1 {
			return fmt.Sprintf("%d columns are not in this file. Review the inbox job to continue.", len(missing))
		}
	}
	return "The input columns need a mapping decision. Review the inbox job to continue."
}
