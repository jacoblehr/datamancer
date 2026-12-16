package server

import (
	"context"
	"errors"
	"net/http"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/importer"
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

func (s *Server) handleImportPreview(w http.ResponseWriter, r *http.Request) {
	var source domain.DatasetSource
	if err := readBody(w, r, &source); err != nil || source.Type != domain.DatasetSourceFile || source.FilePath == "" {
		writeError(w, http.StatusBadRequest, "select a local data file to preview")
		return
	}
	preview, err := importer.PreviewFile(r.Context(), source)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, preview)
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
