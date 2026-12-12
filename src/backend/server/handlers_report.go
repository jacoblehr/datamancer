package server

import (
	"bytes"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"

	"refinery/src/backend/domain"
	"refinery/src/backend/report"
)

// RunReport renders a run as a self-contained HTML report. output names the
// exported file, if any.
func (s *Server) RunReport(run *domain.Run, output string) ([]byte, error) {
	name := run.WorkflowID
	if run.Provenance != nil {
		name = run.Provenance.WorkflowName
	} else if wf, err := s.store.GetWorkflow(run.WorkflowID); err == nil {
		name = wf.Name
	}
	source := func(ref string) string {
		if ds, err := s.store.GetDataset(ref); err == nil {
			if ds.Source.FilePath != "" {
				return filepath.Base(ds.Source.FilePath)
			}
			return ds.Name
		}
		return filepath.Base(ref)
	}
	data := report.Data{Workflow: name, Run: run, Output: output}
	references := map[string]bool{}
	for key := range run.ReferenceInputs {
		references[key] = true
	}
	for _, key := range slices.Sorted(func(yield func(string) bool) {
		for k := range run.InputFiles {
			if !yield(k) {
				return
			}
		}
	}) {
		input := report.Input{Name: key, Source: source(run.InputFiles[key])}
		if ref := run.ReferenceInputs[key]; references[key] && ref != nil {
			input.Mapping = ref.Binding.ColumnMappings
			if ref.Stats != nil {
				input.Rows = ref.Stats.Rows
			}
		} else {
			input.Name = "primary (" + key + ")"
			if run.Binding != nil {
				input.Mapping = run.Binding.ColumnMappings
			}
			if run.InputStats != nil {
				input.Rows = run.InputStats.Rows
			}
		}
		data.Inputs = append(data.Inputs, input)
	}
	for _, artifact := range run.Artifacts {
		if id, ok := artifact.Meta["datasetId"].(string); ok {
			if ds, err := s.store.GetDataset(id); err == nil {
				data.Columns = ds.Columns
			}
		}
	}
	var buf bytes.Buffer
	if err := report.Write(&buf, data); err != nil {
		return nil, fmt.Errorf("render report: %w", err)
	}
	return buf.Bytes(), nil
}

// handleRunReport writes a run's HTML report to outputPath.
func (s *Server) handleRunReport(w http.ResponseWriter, r *http.Request) {
	run, err := s.store.GetRun(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	var req struct {
		OutputPath string `json:"outputPath"`
	}
	if err := readBody(w, r, &req); err != nil || req.OutputPath == "" {
		writeError(w, http.StatusBadRequest, "outputPath is required")
		return
	}
	html, err := s.RunReport(run, "")
	if err != nil {
		s.internalError(w, err)
		return
	}
	if err := os.WriteFile(req.OutputPath, html, 0o644); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"outputPath": req.OutputPath})
}
