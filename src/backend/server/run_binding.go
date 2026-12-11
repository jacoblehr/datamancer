package server

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"refinery/src/backend/binding"
	"refinery/src/backend/domain"
	"refinery/src/backend/duckdb"
	"refinery/src/backend/workflow"
)

// ensureInputContract captures the original schema once, never the next month's
// drifted replacement. The store merges this field into the latest workflow.
func (s *Server) ensureInputContract(wf *domain.Workflow, ds *domain.Dataset, inputID string) (*domain.InputContract, error) {
	if len(wf.InputContracts) == 0 {
		if inputID == "" {
			inputID = "main"
		}
		contract := domain.InputContract{ID: inputID, Name: ds.Name, Required: true}
		for _, column := range ds.Columns {
			contract.Schema = append(contract.Schema, domain.ColumnContract{Name: column.Name, Type: column.Type, Required: true})
		}
		updated, err := s.store.EnsureInputContract(wf.ID, contract)
		if err != nil {
			return nil, err
		}
		*wf = *updated
	}
	if len(wf.InputContracts) != 1 || wf.InputContracts[0].ID == "" {
		return nil, fmt.Errorf("workflow requires one named input contract")
	}
	return &wf.InputContracts[0], nil
}

// compileRun compiles the workflow's saved steps, the only execution model.
// ErrBindingNotReady means a run's input could not be matched to its contract
// without a human decision (review) or at all (blocked).
var ErrBindingNotReady = errors.New("input binding not ready")

func (s *Server) compileRun(wf *domain.Workflow) ([]workflow.PlannedStep, error) {
	return workflow.Compile(wf)
}

func (s *Server) prepareRunInput(ctx context.Context, run *domain.Run, wf *domain.Workflow) (*domain.Dataset, error) {
	var key, input string
	for key, input = range run.InputFiles {
	}
	raw, err := s.runInputMetadata(ctx, input)
	if err != nil {
		return nil, err
	}
	contract, err := s.ensureInputContract(wf, raw, key)
	if err != nil {
		return nil, err
	}
	if key != contract.ID {
		return nil, fmt.Errorf("input key %q does not match contract %q", key, contract.ID)
	}
	var resolved domain.InputBinding
	if run.Binding == nil {
		resolved = binding.Match(*contract, raw)
	} else {
		if run.Binding.DatasetID != raw.ID || run.Binding.ContractID != contract.ID {
			return nil, fmt.Errorf("binding approval belongs to a different dataset or input contract; review the selected input again")
		}
		resolved = binding.Review(*contract, raw, run.Binding.ColumnMappings)
	}
	run.Binding = &resolved
	if resolved.Status != domain.BindingStatusReady {
		if len(resolved.Problems) > 0 {
			return nil, fmt.Errorf("%w: schema binding blocked: %s", ErrBindingNotReady, strings.Join(resolved.Problems, "; "))
		}
		return nil, fmt.Errorf("%w: schema binding needs review; approve the proposed column mappings before running", ErrBindingNotReady)
	}
	if raw.SnapshotPath == "" || s.duckDB == nil {
		return nil, fmt.Errorf("dataset %q has no snapshot", raw.ID)
	}
	raw.ProjectID = wf.ProjectID
	// Binding is a cached step like any other: same input, contract and
	// mappings give the same canonical dataset.
	cacheID := cacheKey("bind", raw, struct {
		Contract domain.InputContract
		Mappings []domain.ColumnMapping
	}{*contract, resolved.ColumnMappings})
	if cached := s.cachedStep(ctx, cacheID); cached != nil {
		return cached, nil
	}
	bound, err := s.sqlDataset(ctx, raw, duckdb.BindingSQL(raw.SnapshotPath, raw.Columns, *contract, resolved))
	if err != nil {
		return nil, err
	}
	return bound, s.recordStepCache(bound, cacheID)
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
