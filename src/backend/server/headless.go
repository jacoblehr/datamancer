package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/duckdb"
	"datamancer/src/backend/workflow"
)

// HeadlessOptions controls how the runner handles input drift.
type HeadlessOptions struct {
	FailOnDrift bool
	// Target optionally replaces outputPath with a database table destination.
	Target *domain.DatasetSource
}

// ErrInputDrift means the run was rejected before execution because its input
// drifted from the previous successful run.
var ErrInputDrift = errors.New("input drift detected; output not written")

// FindingGateError means authoritative compare findings matched a configured
// fail_on category. Its message is deliberately bounded to IDs, categories,
// and counts so cell values never cross the CLI boundary.
type FindingGateError struct {
	RunID    string
	Triggers []domain.CompareGateTrigger
}

func (e *FindingGateError) Error() string {
	parts := make([]string, 0, len(e.Triggers))
	for _, trigger := range e.Triggers {
		parts = append(parts, fmt.Sprintf("%s/%s=%d", trigger.StepID, trigger.Category, trigger.Count))
	}
	return fmt.Sprintf("compare findings gate failed: run %s: %s", e.RunID, strings.Join(parts, ", "))
}

// IsFindingGate reports the distinct data-quality outcome for compare gates.
func IsFindingGate(err error) bool {
	var gate *FindingGateError
	return errors.As(err, &gate)
}

// HeadlessResult is the outcome of RunHeadless.
type HeadlessResult struct {
	Run    *domain.Run
	Output string
}

// RecipeWorkflowID derives a stable workflow ID from a recipe's name, so a
// recipe run repeatedly against the same data directory keeps its captured
// contract, run history, drift baseline and step cache.
func RecipeWorkflowID(name string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(name)))
	return "recipe-" + hex.EncodeToString(sum[:8])
}

// RunHeadless runs a YAML recipe on one input file and exports the result,
// synchronously, with the same engine and binding rules as the desktop app.
// The recipe's explicit contracts and steps replace the stored workflow's;
// declarations without columns and the implicit primary reuse captured schemas.
// Errors wrapping
// ErrBindingNotReady mean the input needs a mapping decision.
func (s *Server) RunHeadless(ctx context.Context, recipeYAML, inputPath, outputPath string) (*HeadlessResult, error) {
	return s.RunHeadlessInputs(ctx, recipeYAML, map[string]string{"": inputPath}, outputPath, HeadlessOptions{})
}

// RunHeadlessInputs is RunHeadless with several inputs, keyed by recipe input
// ID; the key "" means the primary input. With FailOnDrift, ErrInputDrift is
// returned alongside the recorded attempt, and outputPath is left untouched.
func (s *Server) RunHeadlessInputs(ctx context.Context, recipeYAML string, inputPaths map[string]string, outputPath string, options HeadlessOptions) (*HeadlessResult, error) {
	wf, err := parseRecipe(recipeYAML)
	if err != nil {
		return nil, err
	}
	if _, err := workflow.Compile(wf); err != nil {
		return nil, fmt.Errorf("recipe: %w", err)
	}
	wf.ID = RecipeWorkflowID(wf.Name)
	primaryKey := primaryInputKey(wf)
	replacementInputs := domain.ReplacementInputNames(wf)
	if existing, err := s.store.GetWorkflow(wf.ID); err == nil {
		wf.CreatedAt, wf.Version = existing.CreatedAt, existing.Version+1
		reuseHeadlessContracts(wf, existing.InputContracts, primaryKey, inputPaths, replacementInputs)
	}
	// Inputs without columns are normally captured from the first file.
	// Replacement inputs keep even an empty declaration and validate the chosen text
	// fields on each bound snapshot, just like the desktop runner.
	var declared []domain.InputContract
	for _, contract := range wf.InputContracts {
		if len(contract.Schema) > 0 || replacementInputs[contract.ID] {
			declared = append(declared, contract)
		}
	}
	wf.InputContracts = declared
	if err := s.store.SaveWorkflow(wf); err != nil {
		return nil, err
	}

	files := map[string]string{}
	for key, path := range inputPaths {
		if key == "" {
			key = primaryKey
		}
		absInput, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		input, err := s.importDataset(ctx, domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: absInput}, "")
		if err != nil {
			return nil, fmt.Errorf("import %s: %w", path, err)
		}
		files[key] = input.ID
	}
	run := &domain.Run{
		ID: uuid.New().String(), WorkflowID: wf.ID, Status: domain.RunStatusRunning, Phase: domain.RunPhaseParse,
		InputFiles: files, StartedAt: time.Now(),
	}
	if err := s.store.SaveRun(run); err != nil {
		return nil, err
	}
	if err := s.executeRunWithOptions(ctx, run, wf, runOptions{failOnDrift: options.FailOnDrift}); err != nil {
		return &HeadlessResult{Run: run}, err
	}
	if len(run.Artifacts) == 0 {
		return &HeadlessResult{Run: run}, fmt.Errorf("run produced no output")
	}
	outputID, _ := run.Artifacts[0].Meta["datasetId"].(string)
	if options.Target != nil {
		if err := s.exportDataset(ctx, outputID, *options.Target); err != nil {
			return &HeadlessResult{Run: run}, fmt.Errorf("export table %q: %w", options.Target.Table, err)
		}
		return &HeadlessResult{Run: run, Output: string(options.Target.Type) + " table " + options.Target.Table}, nil
	}
	absOutput, err := filepath.Abs(outputPath)
	if err != nil {
		return &HeadlessResult{Run: run}, err
	}
	if err := os.MkdirAll(filepath.Dir(absOutput), 0o755); err != nil {
		return &HeadlessResult{Run: run}, err
	}
	target := domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: absOutput}
	if err := s.exportDataset(ctx, outputID, target); err != nil {
		return &HeadlessResult{Run: run}, fmt.Errorf("export %s: %w", outputPath, err)
	}
	return &HeadlessResult{Run: run, Output: absOutput}, nil
}

// reuseHeadlessContracts keeps captured schemas for recipe declarations without
// columns and for an undeclared primary supplied under the same input key.
func reuseHeadlessContracts(wf *domain.Workflow, captured []domain.InputContract, primaryKey string, inputPaths map[string]string, replacementInputs map[string]bool) {
	for i, contract := range wf.InputContracts {
		if len(contract.Schema) > 0 || replacementInputs[contract.ID] {
			continue
		}
		for _, previous := range captured {
			if previous.ID == contract.ID {
				wf.InputContracts[i] = previous
				break
			}
		}
	}
	if hasInputContract(wf, primaryKey) {
		return
	}
	refs := workflow.ReferencedInputs(wf)
	_, unnamed := inputPaths[""]
	for _, previous := range captured {
		_, named := inputPaths[previous.ID]
		if !refs[previous.ID] && !hasInputContract(wf, previous.ID) && (named || (unnamed && previous.ID == primaryKey)) {
			wf.InputContracts = append(wf.InputContracts, previous)
			return
		}
	}
}

// IsBindingNotReady reports whether err means the input needs a mapping decision.
func IsBindingNotReady(err error) bool { return errors.Is(err, ErrBindingNotReady) }

// IsCheckFailed reports whether a run failed on a data-quality check step.
func IsCheckFailed(err error) bool {
	var failure *duckdb.CheckError
	return errors.As(err, &failure)
}
