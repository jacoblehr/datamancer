package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/duckdb"
	"datamancer/src/backend/exporter"
)

// handleGetFindings returns only the immutable findings snapshot owned by the
// requested run and compare step. The dataset ID is deliberately not public.
func (s *Server) handleGetFindings(w http.ResponseWriter, r *http.Request) {
	runID, stepID := r.PathValue("id"), r.PathValue("stepId")
	run, err := s.store.GetRun(runID)
	if err != nil {
		s.writeLookupError(w, err)
		return
	}
	summary, ok := run.CompareSummaries[stepID]
	if !ok || summary.FindingsDataset == "" {
		writeError(w, http.StatusNotFound, "compare step findings not found")
		return
	}
	qv := r.URL.Query()
	q := duckdb.FindingsQuery{Category: qv.Get("category"), Field: qv.Get("field")}
	q.Offset, _ = strconv.Atoi(qv.Get("offset"))
	q.Limit, _ = strconv.Atoi(qv.Get("limit"))
	if raw := qv.Get("key"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &q.Key); err != nil {
			writeError(w, http.StatusBadRequest, "key must be a JSON object containing the complete normalized composite key")
			return
		}
	}
	findings, err := s.bindingDataset(r.Context(), summary.FindingsDataset)
	if err != nil {
		s.datasetError(w, err)
		return
	}
	page, err := s.duckDB.QueryFindingsPage(r.Context(), findings.SnapshotPath, q, maxGoValueBytes)
	if err != nil {
		s.queryError(w, err)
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
}

func (s *Server) handleGetSourceRows(w http.ResponseWriter, r *http.Request) {
	run, err := s.store.GetRun(r.PathValue("id"))
	if err != nil {
		s.writeLookupError(w, err)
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
	wf, err := s.store.GetWorkflow(run.WorkflowID)
	if err != nil {
		s.writeLookupError(w, err)
		return
	}
	stepIndex := workflowStepIndex(wf, stepID)
	if stepIndex < 0 {
		writeError(w, http.StatusNotFound, "compare step not found")
		return
	}
	paths, err := s.sourceRowSnapshotPaths(r, run, &wf.Steps[stepIndex], ids)
	if err != nil {
		if errors.Is(err, errFindingsNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
		} else {
			s.writeLookupError(w, err)
		}
		return
	}
	response := sourceRowsResponse{Rows: make(map[string]domain.Row, len(ids)), Totals: map[string]int64{"expected": 0, "actual": 0}}
	for _, side := range []string{"expected", "actual"} {
		ordinals := idsBySide(ids, side)
		if len(ordinals) == 0 {
			continue
		}
		found, total, err := s.duckDB.QuerySnapshotOrdinals(r.Context(), paths[side], ordinals, sourceRowsPerSideLimit, maxGoValueBytes)
		if err != nil {
			s.queryError(w, err)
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

func (s *Server) sourceRowSnapshotPaths(r *http.Request, run *domain.Run, step *domain.WorkflowStep, ids []sourceRowID) (map[string]string, error) {
	if run.Provenance == nil || len(run.Provenance.Snapshots) == 0 {
		return nil, errFindingsNotFound
	}
	paths := make(map[string]string, 2)
	wf, err := s.store.GetWorkflow(run.WorkflowID)
	if err != nil {
		return nil, err
	}
	primaryKey := primaryInputKey(wf)
	for _, id := range []string{run.Provenance.Snapshots[primaryKey], run.InputFiles[primaryKey]} {
		if id == "" {
			continue
		}
		meta, lookupErr := s.bindingDataset(r.Context(), id)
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
		meta, lookupErr := s.bindingDataset(r.Context(), id)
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

var errFindingsNotFound = fmt.Errorf("compare step findings not found")

func (s *Server) findingsSnapshot(r *http.Request) (string, error) {
	run, err := s.store.GetRun(r.PathValue("id"))
	if err != nil {
		return "", err
	}
	summary, ok := run.CompareSummaries[r.PathValue("stepId")]
	if !ok || summary.FindingsDataset == "" {
		return "", errFindingsNotFound
	}
	meta, err := s.bindingDataset(r.Context(), summary.FindingsDataset)
	if err != nil {
		return "", err
	}
	if meta.SnapshotPath == "" {
		return "", errFindingsNotFound
	}
	return meta.SnapshotPath, nil
}

func (s *Server) handleExportFindingsCSV(w http.ResponseWriter, r *http.Request) {
	s.handleExportFindings(w, r, ".csv")
}
func (s *Server) handleExportFindingsJSON(w http.ResponseWriter, r *http.Request) {
	s.handleExportFindings(w, r, ".json")
}

func (s *Server) handleExportFindings(w http.ResponseWriter, r *http.Request, format string) {
	path, err := s.findingsSnapshot(r)
	if err != nil {
		if errors.Is(err, errFindingsNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
		} else {
			s.writeLookupError(w, err)
		}
		return
	}
	rows, err := s.duckDB.QuerySnapshot(r.Context(), path)
	if err != nil {
		s.queryError(w, err)
		return
	}
	contentTypes := map[string]string{".csv": "text/csv; charset=utf-8", ".json": "application/x-ndjson; charset=utf-8"}
	w.Header().Set("Content-Type", contentTypes[format])
	w.Header().Set("Content-Disposition", "attachment; filename=\"findings"+format+"\"")
	w.Header().Add("Trailer", "X-Datamancer-Stream-Error")
	streamErr := exporter.StreamFindings(r.Context(), rows, format, w)
	closeErr := rows.Close()
	if err := errors.Join(streamErr, closeErr); err != nil {
		log.Printf("findings export %s/%s failed after response started: %v", r.PathValue("id"), r.PathValue("stepId"), err)
		w.Header().Set("X-Datamancer-Stream-Error", "findings export failed")
	}
}
