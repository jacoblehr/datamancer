package server

import (
	"context"
	"errors"
	"net/http"

	"refinery/src/backend/domain"
	"refinery/src/backend/importer"
)

// ── Import ────────────────────────────────────────────────────────────────────

func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FilePath  string               `json:"filePath"`
		ProjectID string               `json:"projectId,omitempty"`
		Source    domain.DatasetSource `json:"source,omitempty"`
	}
	if err := readBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	source := req.Source
	if source.Type == "" {
		source.Type = domain.DatasetSourceFile
	}
	if source.FilePath == "" && req.FilePath != "" {
		source.FilePath = req.FilePath
	}
	if source.Type == domain.DatasetSourceFile && source.FilePath == "" {
		writeError(w, http.StatusBadRequest, "filePath is required")
		return
	}

	ds, err := s.importDataset(r.Context(), source, req.ProjectID)
	if err != nil {
		if errors.Is(err, errMaterializationLimit) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			s.datasetError(w, err)
		} else {
			writeError(w, http.StatusBadRequest, err.Error())
		}
		return
	}
	// Never send full datasets to the frontend.
	writeJSON(w, http.StatusOK, datasetSummary(ds))
}

// ── SQL utilities ─────────────────────────────────────────────────────────────

func (s *Server) handleSQLTables(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Source domain.DatasetSource `json:"source"`
	}
	if err := readBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	tables, err := importer.ListTables(r.Context(), req.Source)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if tables == nil {
		tables = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tables": tables})
}
