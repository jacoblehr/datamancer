package server

import (
	"context"
	"errors"
	"fmt"
	"maps"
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
	if id := declaredPrimary(wf, refs); id != "" {
		return id
	}
	key := "main"
	for i := 2; refs[key]; i++ {
		key = fmt.Sprintf("main-%d", i)
	}
	return key
}

func declaredPrimary(wf *domain.Workflow, refs map[string]bool) string {
	for _, contract := range wf.InputContracts {
		if !refs[contract.ID] {
			return contract.ID
		}
	}
	return ""
}

// ensureInputContract captures a missing contract without replacing the run's
// workflow definition. Merge the capture into storage only if the latest recipe
// still has a compatible input slot; otherwise capture it only for this run.
func (s *Server) ensureInputContract(ctx context.Context, wf *domain.Workflow, ds *domain.Dataset, key string, reference bool) (*domain.InputContract, error) {
	if key == "" {
		key = primaryInputKey(wf)
	}
	if i := contractIndex(wf, key); i >= 0 {
		return &wf.InputContracts[i], nil
	}
	if !reference {
		if id := declaredPrimary(wf, workflow.DeclaredReferenceInputs(wf)); id != "" {
			return nil, fmt.Errorf("input key %q does not match contract %q", key, id)
		}
	}
	contract := domain.InputContract{ID: key, Name: ds.Name, Required: true}
	for _, column := range ds.Columns {
		contract.Schema = append(contract.Schema, domain.ColumnContract{Name: column.Name, Type: column.Type, Required: true})
	}
	_, err := s.store.EditWorkflow(ctx, wf.ID, func(latest *domain.Workflow) (bool, error) {
		refs := workflow.DeclaredReferenceInputs(latest)
		if refs[key] != reference {
			return false, nil
		}
		if !reference {
			if id := declaredPrimary(latest, refs); id != "" && id != key {
				return false, nil
			}
		}
		if i := contractIndex(latest, key); i >= 0 {
			contract = latest.InputContracts[i]
			return false, nil
		}
		latest.InputContracts = append(latest.InputContracts, contract)
		return true, nil
	})
	if err != nil {
		return nil, err
	}
	// Don't write into a backing array potentially shared by a caller's copy.
	wf.InputContracts = slices.Concat(wf.InputContracts, []domain.InputContract{contract})
	return &contract, nil
}

func contractIndex(wf *domain.Workflow, key string) int {
	return slices.IndexFunc(wf.InputContracts, func(c domain.InputContract) bool { return c.ID == key })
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
	columns := make(map[string][]string, len(bound))
	for key, ds := range bound {
		columns[key] = columnNames(ds)
	}
	if err := checkOmittedColumns(run.Binding, s.primaryColumnUses(wf, columns)); err != nil {
		return nil, nil, fmt.Errorf("input %q: %w", primaryKey, err)
	}
	return primary, bound, nil
}

func (s *Server) prepareInput(ctx context.Context, run *domain.Run, wf *domain.Workflow, key string, reference bool, approval *domain.InputBinding, snapshotsOnly bool) (*domain.Dataset, error) {
	var raw *domain.Dataset
	var err error
	if snapshotsOnly {
		raw, err = s.dataset(run.InputFiles[key])
	} else {
		raw, err = s.runInputMetadata(ctx, run.InputFiles[key])
	}
	if err != nil {
		return nil, err
	}
	contract, err := s.ensureInputContract(ctx, wf, raw, key, reference)
	if err != nil {
		return nil, err
	}
	// Every route, attended or not, goes on without a missing column that no
	// enabled step reads; the run's binding lists it.
	uses := s.columnUses(wf, *contract, reference)
	var resolved domain.InputBinding
	switch {
	case approval == nil:
		resolved = binding.MatchUses(*contract, raw, uses)
	case approval.DatasetID != raw.ID || approval.ContractID != contract.ID:
		return nil, fmt.Errorf("binding approval belongs to a different dataset or input contract; review the selected input again")
	default:
		resolved = binding.ReviewUses(*contract, raw, approval.ColumnMappings, uses)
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
	renames := make(map[string]any, len(resolved.ColumnMappings))
	for _, mapping := range resolved.ColumnMappings {
		if !mapping.Missing {
			renames[mapping.ActualName] = mapping.ExpectedName
		}
	}
	kinds := duckdb.TransformTimestampKinds(raw, nil, domain.TransformSpec{
		Op: domain.OpRenameColumns, Params: map[string]any{"mapping": renames},
	})
	return s.sqlDatasetWithTimestamps(ctx, &source, query, cacheID, meta, kinds, nil)
}

func bindingQuery(raw *domain.Dataset, contract domain.InputContract, resolved domain.InputBinding) string {
	if raw.HasSourceOrdinal() {
		return duckdb.BindingSQLWithOrdinal(raw.SnapshotPath, raw.Columns, contract, resolved)
	}
	return duckdb.BindingSQL(raw.SnapshotPath, raw.Columns, contract, resolved)
}

// columnUses is the dependency analysis for the input contract describes.
func (s *Server) columnUses(wf *domain.Workflow, contract domain.InputContract, reference bool) workflow.ColumnUses {
	if !reference {
		return s.primaryColumnUses(wf, nil)
	}
	columns := make([]string, len(contract.Schema))
	for i, column := range contract.Schema {
		columns[i] = column.Name
	}
	return workflow.ReferenceColumnUses(wf, contract.ID, columns)
}

// primaryColumnUses reads reference columns from bound, the columns of the
// run's selected references as their contracts bind them, when given; else
// from a step's fixed dataset or the reference's saved contract.
func (s *Server) primaryColumnUses(wf *domain.Workflow, bound map[string][]string) workflow.ColumnUses {
	return workflow.PrimaryColumnUses(wf, func(spec domain.TransformSpec) ([]string, bool) {
		input, _ := spec.Params["input"].(string)
		if input == "" {
			id, _ := spec.Params["dataset"].(string)
			ds, err := s.dataset(id)
			if err != nil {
				return nil, false
			}
			return columnNames(ds), true
		}
		if columns, selected := bound[input]; selected {
			return columns, true
		}
		i := contractIndex(wf, input)
		if i < 0 || len(wf.InputContracts[i].Schema) == 0 {
			return nil, false
		}
		var columns []string
		for _, column := range wf.InputContracts[i].Schema {
			columns = append(columns, column.Name)
		}
		return columns, true
	})
}

func columnNames(ds *domain.Dataset) []string {
	names := make([]string, len(ds.Columns))
	for i, column := range ds.Columns {
		names[i] = column.Name
	}
	return names
}

// referenceSelection is a reference input chosen for the next run, with any
// column mappings already reviewed for it.
type referenceSelection struct {
	DatasetID      string                  `json:"datasetId"`
	ColumnMappings *[]domain.ColumnMapping `json:"columnMappings,omitempty"`
}

// selectedReferenceColumns names the columns each selected reference will have
// once a run binds it, so the check before a run judges what the run will.
func (s *Server) selectedReferenceColumns(ctx context.Context, wf *domain.Workflow, selected map[string]referenceSelection) (map[string][]string, error) {
	columns := make(map[string][]string, len(selected))
	refs := workflow.ReferencedInputs(wf)
	for _, key := range slices.Sorted(maps.Keys(selected)) {
		if !refs[key] {
			return nil, fmt.Errorf("unknown reference input %q", key)
		}
		raw, err := s.dataset(selected[key].DatasetID)
		if err != nil {
			return nil, fmt.Errorf("reference input %q: %w", key, err)
		}
		contract, err := s.ensureInputContract(ctx, wf, raw, key, true)
		if err != nil {
			return nil, fmt.Errorf("reference input %q: %w", key, err)
		}
		uses := s.columnUses(wf, *contract, true)
		resolved := binding.MatchUses(*contract, raw, uses)
		if mappings := selected[key].ColumnMappings; mappings != nil {
			resolved = binding.ReviewUses(*contract, raw, *mappings, uses)
		}
		columns[key] = boundColumnNames(raw, resolved)
	}
	return columns, nil
}

// boundColumnNames mirrors duckdb.BindingSQL: the input's columns under their
// contract names, then the missing ones it fills with empty values.
func boundColumnNames(raw *domain.Dataset, resolved domain.InputBinding) []string {
	renames := map[string]string{}
	var missing []string
	for _, mapping := range resolved.ColumnMappings {
		switch {
		case mapping.Unused:
		case mapping.Missing:
			missing = append(missing, mapping.ExpectedName)
		default:
			renames[mapping.ActualName] = mapping.ExpectedName
		}
	}
	names := columnNames(raw)
	for i, name := range names {
		if target, ok := renames[name]; ok {
			names[i] = target
		}
	}
	return append(names, missing...)
}

// checkOmittedColumns rechecks the columns left out against the reference
// files themselves, which may have more columns than their contracts.
func checkOmittedColumns(resolved *domain.InputBinding, uses workflow.ColumnUses) error {
	for i := range resolved.ColumnMappings {
		mapping := &resolved.ColumnMappings[i]
		if !mapping.Unused {
			continue
		}
		if steps := uses.Steps(mapping.ExpectedName); len(steps) > 0 {
			mapping.Unused, mapping.UsedBy = false, steps
			resolved.Status = domain.BindingStatusBlocked
			resolved.Problems = append(resolved.Problems, fmt.Sprintf("required column %q is not mapped", mapping.ExpectedName))
		}
	}
	if resolved.Status != domain.BindingStatusReady {
		return fmt.Errorf("%w: schema binding blocked: %s", ErrBindingNotReady, strings.Join(resolved.Problems, "; "))
	}
	return nil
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
	if spec.Op == domain.OpReplaceFromInput {
		spec.BoundReferenceID = dataset.ID
		return spec, nil
	}
	params := make(map[string]any, len(spec.Params))
	maps.Copy(params, spec.Params)
	delete(params, "input")
	params["dataset"] = dataset.ID
	spec.Params = params
	return spec, nil
}
