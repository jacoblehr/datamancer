package server

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/importer"
)

// ── Import ────────────────────────────────────────────────────────────────────

func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FilePath  string               `json:"filePath"`
		ProjectID string               `json:"projectId,omitempty"`
		Source    domain.DatasetSource `json:"source"`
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
		s.writeInputErr(w, err)
		return
	}
	// Never send full datasets to the frontend.
	writeJSON(w, http.StatusOK, *ds)
}

// handleValidateImportFile checks a launcher selection before any project is created.
// The importer still checks the contents when it reads the file.
func (s *Server) handleValidateImportFile(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FilePath string `json:"filePath"`
	}
	if err := readBody(w, r, &req); err != nil || req.FilePath == "" {
		writeError(w, http.StatusBadRequest, "Select a local data file.")
		return
	}
	switch strings.ToLower(filepath.Ext(req.FilePath)) {
	case ".csv", ".tsv", ".xlsx", ".json", ".parquet":
	default:
		writeError(w, http.StatusUnprocessableEntity, "Choose a CSV, TSV, XLSX, JSON or Parquet file.")
		return
	}
	info, err := os.Stat(req.FilePath)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "Could not access the selected file.")
		return
	}
	if !info.Mode().IsRegular() {
		writeError(w, http.StatusUnprocessableEntity, "Choose a regular file, not a folder or special file.")
		return
	}
	if info.Size() == 0 {
		writeError(w, http.StatusUnprocessableEntity, "This file has no rows.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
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
