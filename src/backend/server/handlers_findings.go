package server

import (
	"encoding/json"
	"net/http"
	"strconv"

	"datamancer/src/backend/duckdb"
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
