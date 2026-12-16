package server

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"datamancer/src/backend/binding"
	"datamancer/src/backend/domain"
	"datamancer/src/backend/duckdb"
	"datamancer/src/backend/workflow"
)

// primaryInputKey returns the declared primary ID, or an unused default.
func primaryInputKey(wf *domain.Workflow) string {
	refs := workflow.DeclaredReferenceInputs(wf)
	for _, contract := range wf.InputContracts {
		if !refs[contract.ID] {
			return contract.ID
		}
	}
	key := "main"
	for i := 2; refs[key]; i++ {
		key = fmt.Sprintf("main-%d", i)
	}
	return key
}

// ensureInputContract captures the first dataset's schema for a new input;
// the store merges the capture into the latest workflow.
func (s *Server) ensureInputContract(wf *domain.Workflow, ds *domain.Dataset, key string, reference bool) (*domain.InputContract, error) {
	if key == "" {
		key = primaryInputKey(wf)
	}
	find := func() *domain.InputContract {
		for i := range wf.InputContracts {
			if wf.InputContracts[i].ID == key {
				return &wf.InputContracts[i]
			}
		}
		return nil
	}
	if contract := find(); contract != nil {
		return contract, nil
	}
	primaries := 0
	refs := workflow.DeclaredReferenceInputs(wf)
	for _, c := range wf.InputContracts {
		if !refs[c.ID] {
			primaries++
		}
	}
	if !reference && primaries > 0 {
		for _, c := range wf.InputContracts {
			if !refs[c.ID] {
				return nil, fmt.Errorf("input key %q does not match contract %q", key, c.ID)
			}
		}
	}
	contract := domain.InputContract{ID: key, Name: ds.Name, Required: true}
	for _, column := range ds.Columns {
		contract.Schema = append(contract.Schema, domain.ColumnContract{Name: column.Name, Type: column.Type, Required: true})
	}
	updated, err := s.store.EnsureInputContract(wf.ID, contract)
	if err != nil {
		return nil, err
	}
	*wf = *updated
	if contract := find(); contract != nil {
		return contract, nil
	}
	return nil, fmt.Errorf("input contract %q could not be captured", key)
}

// ErrBindingNotReady means a run's input could not be matched to its contract
// without a human decision (review) or at all (blocked).
var ErrBindingNotReady = errors.New("input binding not ready")

// runInputKeys splits a run's inputs into the primary input key and the
// reference inputs used by enabled steps; every reference must be given.
func runInputKeys(run *domain.Run, wf *domain.Workflow) (string, []string, error) {
	refs := workflow.ReferencedInputs(wf)
	var primary []string
	for key := range run.InputFiles {
		if !refs[key] {
			primary = append(primary, key)
		}
	}
	if len(primary) != 1 {
		return "", nil, fmt.Errorf("a run needs exactly one primary input (got %d); other inputs must be used as named references", len(primary))
	}
	var references []string
	for key := range refs {
		if _, ok := run.InputFiles[key]; !ok {
			return "", nil, fmt.Errorf("input %q is used by a workflow step but was not provided", key)
		}
		references = append(references, key)
	}
	sort.Strings(references)
	return primary[0], references, nil
}

// prepareRunInputs binds the primary and every reference, revalidating any
// explicitly reviewed mappings against the captured dataset and contract.
func (s *Server) prepareRunInputs(ctx context.Context, run *domain.Run, wf *domain.Workflow, approvals map[string]domain.InputBinding, snapshotsOnly bool) (*domain.Dataset, map[string]*domain.Dataset, error) {
	primaryKey, references, err := runInputKeys(run, wf)
	if err != nil {
		return nil, nil, err
	}
	for key := range approvals {
		if !slices.Contains(references, key) {
			return nil, nil, fmt.Errorf("binding approval for unknown reference input %q", key)
		}
	}
	primary, err := s.prepareInput(ctx, run, wf, primaryKey, false, run.Binding, snapshotsOnly)
	if err != nil {
		return nil, nil, fmt.Errorf("input %q: %w", primaryKey, err)
	}
	bound := make(map[string]*domain.Dataset, len(references))
	run.ReferenceInputs = make(map[string]*domain.RunReferenceInput, len(references))
	for _, key := range references {
		var approval *domain.InputBinding
		if reviewed, ok := approvals[key]; ok {
			approval = &reviewed
		}
		ds, err := s.prepareInput(ctx, run, wf, key, true, approval, snapshotsOnly)
		if err != nil {
			return nil, nil, fmt.Errorf("input %q: %w", key, err)
		}
		run.ReferenceInputs[key].DatasetID = ds.ID
		bound[key] = ds
	}
	return primary, bound, nil
}

func (s *Server) prepareInput(ctx context.Context, run *domain.Run, wf *domain.Workflow, key string, reference bool, approval *domain.InputBinding, snapshotsOnly bool) (*domain.Dataset, error) {
	var raw *domain.Dataset
	var err error
	if snapshotsOnly {
		raw, err = s.bindingDataset(ctx, run.InputFiles[key])
	} else {
		raw, err = s.runInputMetadata(ctx, run.InputFiles[key])
	}
	if err != nil {
		return nil, err
	}
	contract, err := s.ensureInputContract(wf, raw, key, reference)
	if err != nil {
		return nil, err
	}
	var resolved domain.InputBinding
	switch {
	case approval == nil:
		resolved = binding.Match(*contract, raw)
	case approval.DatasetID != raw.ID || approval.ContractID != contract.ID:
		return nil, fmt.Errorf("binding approval belongs to a different dataset or input contract; review the selected input again")
	default:
		resolved = binding.Review(*contract, raw, approval.ColumnMappings)
	}
	if reference {
		run.ReferenceInputs[key] = &domain.RunReferenceInput{Binding: resolved}
	} else {
		run.Binding = &resolved
	}
	if resolved.Status != domain.BindingStatusReady {
		if len(resolved.Problems) > 0 {
			return nil, fmt.Errorf("%w: schema binding blocked: %s", ErrBindingNotReady, strings.Join(resolved.Problems, "; "))
		}
		return nil, fmt.Errorf("%w: schema binding needs review; approve the proposed column mappings before running", ErrBindingNotReady)
	}
	if raw.SnapshotPath == "" {
		return nil, fmt.Errorf("dataset %q has no snapshot", raw.ID)
	}
	var meta map[string]string
	if !reference {
		meta = map[string]string{producedByMeta: producedByRun}
	}
	return s.boundSnapshot(ctx, raw, wf.ProjectID, *contract, resolved, meta)
}

// boundSnapshot shares canonical snapshots between preview and run when the
// input, contract and resolved column mappings match within a project.
func (s *Server) boundSnapshot(ctx context.Context, raw *domain.Dataset, projectID string, contract domain.InputContract, resolved domain.InputBinding, meta map[string]string) (*domain.Dataset, error) {
	source := *raw
	source.ProjectID = projectID
	cacheID := cacheKey("bind", &source, struct {
		Contract domain.InputContract
		Mappings []domain.ColumnMapping
	}{contract, resolved.ColumnMappings})
	if cached := s.cachedStep(ctx, cacheID); cached != nil {
		return cached, nil
	}
	query := bindingQuery(raw, contract, resolved)
	return s.sqlDataset(ctx, &source, query, cacheID, meta)
}

func bindingQuery(raw *domain.Dataset, contract domain.InputContract, resolved domain.InputBinding) string {
	if raw.Meta != nil && raw.Meta["sourceOrdinal"] == "true" {
		return duckdb.BindingSQLWithOrdinal(raw.SnapshotPath, raw.Columns, contract, resolved)
	}
	return duckdb.BindingSQL(raw.SnapshotPath, raw.Columns, contract, resolved)
}

// resolveInputs supplies the run's bound dataset for a named reference
// (part of the step cache key).
func resolveInputs(spec domain.TransformSpec, bound map[string]*domain.Dataset) (domain.TransformSpec, error) {
	input, _ := spec.Params["input"].(string)
	if input == "" {
		return spec, nil
	}
	dataset, ok := bound[input]
	if !ok {
		return spec, fmt.Errorf("input %q was not provided", input)
	}
	if spec.Op == domain.OpApplyCorrections {
		spec.BoundReferenceID = dataset.ID
		return spec, nil
	}
	params := make(map[string]any, len(spec.Params))
	for k, v := range spec.Params {
		params[k] = v
	}
	delete(params, "input")
	params["dataset"] = dataset.ID
	spec.Params = params
	return spec, nil
}

func (s *Server) bindingDataset(ctx context.Context, id string) (*domain.Dataset, error) {
	if _, ok := s.getDatasetSummary(id); !ok {
		if err := s.restoreDataset(ctx, id); err != nil {
			return nil, err
		}
	}
	summary, ok := s.getDatasetSummary(id)
	if !ok {
		return nil, fmt.Errorf("dataset disappeared while preparing schema binding")
	}
	return &summary, nil
}
