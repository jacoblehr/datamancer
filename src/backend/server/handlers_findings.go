package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/duckdb"
	"datamancer/src/backend/recipe"
	"datamancer/src/backend/store"
)

// handleGetFindings returns only the immutable findings snapshot owned by the
// requested run and compare step. The dataset ID is deliberately not public.
func (s *Server) handleGetFindings(w http.ResponseWriter, r *http.Request) {
	runID, stepID := r.PathValue("id"), r.PathValue("stepId")
	run, err := s.store.GetRun(runID)
	if err != nil {
		s.writeErr(w, err)
		return
	}
	summary, ok := run.CompareSummaries[stepID]
	if !ok || summary.FindingsDataset == "" {
		writeError(w, http.StatusNotFound, "compare step findings not found")
		return
	}
	qv := r.URL.Query()
	q := duckdb.FindingsQuery{Category: qv.Get("category"), Field: qv.Get("field"), FieldResult: qv.Get("fieldResult")}
	q.Offset, _ = strconv.Atoi(qv.Get("offset"))
	q.Limit, _ = strconv.Atoi(qv.Get("limit"))
	if raw := qv.Get("key"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &q.Key); err != nil {
			writeError(w, http.StatusBadRequest, "key must be a JSON object containing the complete normalized composite key")
			return
		}
	}
	findings, err := s.dataset(summary.FindingsDataset)
	if err != nil {
		s.writeErr(w, err)
		return
	}
	page, err := s.duckDB.QueryFindingsPage(r.Context(), findings.SnapshotPath, q, maxPageBytes)
	if err != nil {
		s.writeInputErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"summary": summary, "page": page})
}

const (
	sourceRowsPerSideLimit = 50
	sourceRowsMaxIDs       = 1000
)

// sourceRowsResponse deliberately contains no snapshot or findings dataset IDs.
type sourceRowsResponse struct {
	Rows    map[string]domain.Row `json:"rows"`
	Absent  []string              `json:"absent,omitempty"`
	Omitted []string              `json:"omitted,omitempty"`
	Totals  map[string]int64      `json:"totals"`
	Trace   *comparisonTrace      `json:"trace,omitempty"`
}

type comparisonTrace struct {
	ExpectedColumn     string  `json:"expectedColumn"`
	ActualColumn       string  `json:"actualColumn"`
	ExpectedExpression string  `json:"expectedExpression,omitempty"`
	ActualExpression   string  `json:"actualExpression,omitempty"`
	Absolute           float64 `json:"absolute"`
	Relative           float64 `json:"relative"`
}

// capturedComparisonTrace describes the saved compare rule, not the current editor state.
// Intermediate upstream values are not reconstructed.
func capturedComparisonTrace(step *domain.WorkflowStep, field string) *comparisonTrace {
	params, _ := step.Config["params"].(map[string]any)
	spec, err := domain.ParseCompareSpec(params)
	// A run captured with a zone that is now refused still shows its rule.
	if (err != nil && !errors.Is(err, domain.ErrCompareTimezone)) || field == "" {
		return nil
	}
	for _, mapping := range spec.Fields {
		if mapping.Expected == field {
			return &comparisonTrace{mapping.Expected, mapping.Actual, mapping.ExpectedExpression, mapping.ActualExpression, mapping.Absolute, mapping.Relative}
		}
	}
	if len(spec.Fields) == 0 {
		return &comparisonTrace{ExpectedColumn: field, ActualColumn: field}
	}
	return nil
}

func (s *Server) handleGetSourceRows(w http.ResponseWriter, r *http.Request) {
	run, err := s.store.GetRun(r.PathValue("id"))
	if err != nil {
		s.writeErr(w, err)
		return
	}
	stepID := r.PathValue("stepId")
	if _, ok := run.CompareSummaries[stepID]; !ok {
		writeError(w, http.StatusNotFound, "compare step not found")
		return
	}
	ids, err := sourceRowIDs(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var wf *domain.Workflow
	captured := run.Provenance != nil && run.Provenance.Recipe != ""
	if captured {
		wf, err = recipe.Decode(run.Provenance.Recipe)
	} else {
		wf, err = s.store.GetWorkflow(run.WorkflowID)
	}
	if err != nil {
		s.writeErr(w, err)
		return
	}
	stepIndex := workflowStepIndex(wf, stepID)
	if stepIndex < 0 {
		writeError(w, http.StatusNotFound, "compare step not found")
		return
	}
	step := &wf.Steps[stepIndex]
	paths, err := s.sourceRowSnapshotPaths(run, wf, step, ids)
	if err != nil {
		s.writeErr(w, err)
		return
	}
	response := sourceRowsResponse{Rows: make(map[string]domain.Row, len(ids)), Totals: map[string]int64{"expected": 0, "actual": 0}}
	if captured {
		response.Trace = capturedComparisonTrace(step, r.URL.Query().Get("field"))
	}
	for _, side := range []string{"expected", "actual"} {
		ordinals := idsBySide(ids, side)
		if len(ordinals) == 0 {
			continue
		}
		found, total, err := s.duckDB.QuerySnapshotOrdinals(r.Context(), paths[side], ordinals, sourceRowsPerSideLimit, maxPageBytes)
		if err != nil {
			s.writeInputErr(w, err)
			return
		}
		response.Totals[side] = total
		for _, id := range ids {
			if id.side != side {
				continue
			}
			row, ok := found[id.ordinal]
			if !ok {
				if total <= int64(len(found)) {
					response.Absent = append(response.Absent, id.raw)
				} else {
					response.Omitted = append(response.Omitted, id.raw)
				}
				continue
			}
			response.Rows[id.raw] = row
		}
	}
	writeJSON(w, http.StatusOK, response)
}

type sourceRowID struct {
	raw     string
	side    string
	ordinal int64
}

func sourceRowIDs(r *http.Request) ([]sourceRowID, error) {
	var values []string
	for _, value := range r.URL.Query()["ids"] {
		values = append(values, strings.Split(value, ",")...)
	}
	if len(values) == 0 || len(values) > sourceRowsMaxIDs*2 {
		return nil, fmt.Errorf("ids must contain between 1 and %d side-qualified source IDs", sourceRowsMaxIDs*2)
	}
	seen := map[string]bool{}
	result := make([]sourceRowID, 0, len(values))
	counts := map[string]int{}
	for _, raw := range values {
		parts := strings.Split(raw, ":")
		if len(parts) != 2 || (parts[0] != "expected" && parts[0] != "actual") || parts[1] == "" {
			return nil, fmt.Errorf("source IDs must use expected:N or actual:N")
		}
		ordinal, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil || ordinal < 0 {
			return nil, fmt.Errorf("source IDs must use non-negative ordinals")
		}
		if seen[raw] {
			continue
		}
		seen[raw] = true
		counts[parts[0]]++
		if counts[parts[0]] > sourceRowsMaxIDs {
			return nil, fmt.Errorf("at most %d source IDs may be requested per side", sourceRowsMaxIDs)
		}
		result = append(result, sourceRowID{raw: raw, side: parts[0], ordinal: ordinal})
	}
	return result, nil
}

func idsBySide(ids []sourceRowID, side string) []int64 {
	result := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id.side == side {
			result = append(result, id.ordinal)
		}
	}
	return result
}

func (s *Server) sourceRowSnapshotPaths(run *domain.Run, wf *domain.Workflow, step *domain.WorkflowStep, ids []sourceRowID) (map[string]string, error) {
	if run.Provenance == nil || len(run.Provenance.Snapshots) == 0 {
		return nil, errFindingsNotFound
	}
	paths := make(map[string]string, 2)
	primaryKey := primaryInputKey(wf)
	for _, id := range []string{run.Provenance.Snapshots[primaryKey], run.InputFiles[primaryKey]} {
		if id == "" {
			continue
		}
		meta, lookupErr := s.dataset(id)
		if lookupErr == nil && meta.SnapshotPath != "" {
			paths["expected"] = meta.SnapshotPath
			break
		}
	}
	params, _ := step.Config["params"].(map[string]any)
	input, _ := params["input"].(string)
	if input == "" {
		return nil, fmt.Errorf("actual source snapshot not found: compare input is missing")
	}
	if _, ok := run.ReferenceInputs[input]; !ok {
		return nil, fmt.Errorf("actual source snapshot not found: compare input %q is not a recorded reference", input)
	}
	for _, id := range []string{run.Provenance.Snapshots[input], run.InputFiles[input]} {
		if id == "" {
			continue
		}
		meta, lookupErr := s.dataset(id)
		if lookupErr == nil && meta.SnapshotPath != "" {
			paths["actual"] = meta.SnapshotPath
			break
		}
	}
	for _, id := range ids {
		if paths[id.side] == "" {
			return nil, fmt.Errorf("%s source snapshot not found", id.side)
		}
	}
	return paths, nil
}

var errFindingsNotFound = fmt.Errorf("compare step findings %w", store.ErrNotFound)

// findingsDataset is the findings snapshot a run's compare step produced.
func (s *Server) findingsDataset(r *http.Request) (*domain.Dataset, error) {
	run, err := s.store.GetRun(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	summary, ok := run.CompareSummaries[r.PathValue("stepId")]
	if !ok || summary.FindingsDataset == "" {
		return nil, errFindingsNotFound
	}
	return s.dataset(summary.FindingsDataset)
}

// handleExportFindings writes a compare step's findings to outputPath as
// canonical CSV (.csv) or newline-delimited JSON (.json, .ndjson), byte-identical
// for identical findings.
func (s *Server) handleExportFindings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OutputPath string `json:"outputPath"`
	}
	if err := readBody(w, r, &req); err != nil || req.OutputPath == "" {
		writeError(w, http.StatusBadRequest, "outputPath is required")
		return
	}
	if hasDotDot(req.OutputPath) {
		writeError(w, http.StatusBadRequest, dotDotRefused)
		return
	}
	if err := s.checkDestination(req.OutputPath); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	findings, err := s.findingsDataset(r)
	if err != nil {
		s.writeErr(w, err)
		return
	}
	if err := s.exportFindings(r.Context(), findings, req.OutputPath); err != nil {
		s.writeInputErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"outputPath": req.OutputPath})
}
