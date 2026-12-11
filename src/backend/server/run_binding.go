package server

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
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

func (s *Server) compileRun(wf *domain.Workflow) ([]workflow.PlannedStep, error) {
	nodes, err := s.store.ListNodesByWorkflow(wf.ID)
	if err != nil {
		return nil, err
	}
	if len(nodes) > 0 {
		return nil, fmt.Errorf("workflow contains experimental graph nodes; graph execution is not supported by the saved-step runner")
	}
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
			return nil, fmt.Errorf("schema binding blocked: %s", strings.Join(resolved.Problems, "; "))
		}
		return nil, fmt.Errorf("schema binding needs review; approve the proposed column mappings before running")
	}
	if raw.SnapshotPath != "" && s.duckDB != nil {
		raw.ProjectID = wf.ProjectID
		return s.sqlDataset(ctx, raw, duckdb.BindingSQL(raw.SnapshotPath, raw.Columns, *contract, resolved))
	}
	raw, err = s.loadDataset(ctx, raw.ID, 0)
	if err != nil {
		return nil, err
	}
	bound, err := binding.Apply(*contract, raw, resolved)
	if err != nil {
		return nil, err
	}
	bound.ID = uuid.New().String()
	bound.SourceID = raw.ID
	bound.Source = domain.DatasetSource{}
	bound.SnapshotPath = ""
	bound.ProjectID = wf.ProjectID
	bound.CreatedAt = time.Now()
	return bound, nil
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
