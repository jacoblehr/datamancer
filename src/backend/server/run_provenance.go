package server

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"os"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/recipe"
	"datamancer/src/backend/scheduler"

	"github.com/google/uuid"
)

var engineBuild = engineVersion()

func engineVersion() string {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return "build metadata unavailable"
	}
	var s strings.Builder
	s.WriteString(bi.Main.Version + " (" + bi.GoVersion + ")")
	for _, info := range bi.Settings {
		if info.Key == "vcs.revision" || (info.Key == "vcs.modified" && info.Value == "true") {
			s.WriteString("; " + info.Key + "=" + info.Value)
		}
	}
	for _, dep := range bi.Deps {
		if dep.Path == "github.com/duckdb/duckdb-go/v2" || dep.Path == "github.com/marcboeker/go-duckdb" {
			s.WriteString("; DuckDB Go " + dep.Version)
			break
		}
	}
	return s.String()
}

func captureRunProvenance(run *domain.Run, wf *domain.Workflow) error {
	text, err := recipe.Marshal(wf)
	if err != nil {
		return fmt.Errorf("capture run recipe: %w", err)
	}
	p := &domain.RunProvenance{WorkflowName: wf.Name, Recipe: text,
		RecipeSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(text))), Engine: engineBuild,
		Snapshots: make(map[string]string)}
	if run.Binding != nil && run.Binding.DatasetID != "" {
		p.Snapshots[primaryInputKey(wf)] = run.Binding.DatasetID
	}
	for key, ref := range run.ReferenceInputs {
		if ref != nil && ref.Binding.DatasetID != "" {
			p.Snapshots[key] = ref.Binding.DatasetID
		}
	}
	run.Provenance = p
	return nil
}

func (s *Server) handleReplayRun(w http.ResponseWriter, r *http.Request) {
	original, err := s.store.GetRun(r.PathValue("id"))
	if err != nil {
		s.writeLookupError(w, err)
		return
	}
	wf, run, refs, err := s.prepareReplay(original)
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if err := s.store.SaveRun(run); err != nil {
		s.internalError(w, err)
		return
	}
	// This queues the ordinary runner but never exports or modifies today's
	// workflow, selected inputs, or later runs' drift baselines.
	accepted := *run
	if _, err := s.sched.Submit(scheduler.QueueLocalTransform, func(ctx context.Context) error {
		return s.executeRunWithOptions(ctx, run, wf, runOptions{referenceBindings: refs})
	}, scheduler.WithIDs(run.ID, wf.ID, "")); err != nil {
		s.recordFailure(run, err.Error())
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, &accepted)
}

func (s *Server) prepareReplay(original *domain.Run) (*domain.Workflow, *domain.Run, map[string]domain.InputBinding, error) {
	p := original.Provenance
	if p == nil || p.Recipe == "" || fmt.Sprintf("%x", sha256.Sum256([]byte(p.Recipe))) != p.RecipeSHA256 {
		return nil, nil, nil, fmt.Errorf("replay unavailable: the original recipe is missing or invalid")
	}
	if original.Status != domain.RunStatusSucceeded && original.Status != domain.RunStatusFailed {
		return nil, nil, nil, fmt.Errorf("replay unavailable: the run has no complete replay record")
	}
	wf, err := recipe.Unmarshal(p.Recipe)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("replay unavailable: %w", err)
	}
	current, err := s.store.GetWorkflow(original.WorkflowID)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("replay unavailable: the workflow was removed")
	}
	wf.ID, wf.ProjectID = current.ID, current.ProjectID
	primary, keys, err := runInputKeys(original, wf)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("replay unavailable: %w", err)
	}
	files := make(map[string]string)
	for _, key := range slices.Concat([]string{primary}, keys) {
		id := p.Snapshots[key]
		ds, err := s.store.GetDataset(id)
		if err != nil || ds.SnapshotPath == "" {
			return nil, nil, nil, fmt.Errorf("replay unavailable: captured snapshot for %q is missing", key)
		}
		if info, err := os.Stat(ds.SnapshotPath); err != nil || !info.Mode().IsRegular() {
			return nil, nil, nil, fmt.Errorf("replay unavailable: captured snapshot for %q is missing", key)
		}
		files[key] = id
	}
	if original.Binding == nil || original.Binding.Status != domain.BindingStatusReady || original.Binding.DatasetID != files[primary] {
		return nil, nil, nil, fmt.Errorf("replay unavailable: the original primary mapping is missing")
	}
	refs := make(map[string]domain.InputBinding)
	for _, key := range keys {
		ref := original.ReferenceInputs[key]
		if ref == nil || ref.Binding.Status != domain.BindingStatusReady || ref.Binding.DatasetID != files[key] {
			return nil, nil, nil, fmt.Errorf("replay unavailable: the original mapping for %q is missing", key)
		}
		refs[key] = ref.Binding
	}
	return wf, &domain.Run{ID: uuid.NewString(), WorkflowID: wf.ID, InputFiles: files, Binding: original.Binding,
		ReplayedFrom: original.ID, Status: domain.RunStatusRunning, Phase: domain.RunPhaseParse, StartedAt: time.Now()}, refs, nil
}
