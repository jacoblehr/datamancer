package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"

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
