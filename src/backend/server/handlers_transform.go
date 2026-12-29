package server

import (
	"net/http"

	"datamancer/src/backend/binding"
	"datamancer/src/backend/domain"
	"datamancer/src/backend/workflow"
)

// ── Transform ─────────────────────────────────────────────────────────────────

func (s *Server) handleTransformPreview(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DatasetID   string               `json:"datasetId"`
		Spec        domain.TransformSpec `json:"spec"`
		PreviewRows int                  `json:"previewRows"`
	}
	if err := readBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	rows := req.PreviewRows
	if rows <= 0 || rows > 1000 {
		rows = 100
	}
	ds, err := s.dataset(req.DatasetID)
	if err != nil {
		s.writeErr(w, err)
		return
	}
	if err := checkPageShape(ds, rows); err != nil {
		s.writeErr(w, err)
		return
	}
	// The real transform runs over the whole snapshot; only the first rows of
	// input and result, and full-data counts, come back.
	diff, err := s.duckDB.Preview(r.Context(), ds, req.Spec, s.datasetResolver(r.Context()), rows, maxPageBytes)
	if err != nil {
		s.writeInputErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, diff)
}

// ── Binding ───────────────────────────────────────────────────────────────────

// handleBind captures the initial contract once and revalidates manual edits.
// Calling it for a later input never replaces an existing baseline schema.
func (s *Server) handleBind(w http.ResponseWriter, r *http.Request) {
	var req struct {
		WorkflowID     string                  `json:"workflowId"`
		DatasetID      string                  `json:"datasetId"`
		InputID        string                  `json:"inputId,omitempty"`
		ColumnMappings *[]domain.ColumnMapping `json:"columnMappings,omitempty"`
		// References are the reference inputs selected alongside a primary one.
		References map[string]referenceSelection `json:"references,omitempty"`
	}
	if err := readBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	wf, err := s.store.GetWorkflow(req.WorkflowID)
	if err != nil {
		s.writeErr(w, err)
		return
	}
	ds, err := s.dataset(req.DatasetID)
	if err != nil {
		s.writeErr(w, err)
		return
	}
	key := req.InputID
	primary := primaryInputKey(wf)
	if key == "" {
		key = primary
	}
	reference := workflow.ReferencedInputs(wf)[key]
	if !reference && key != primary {
		writeError(w, http.StatusUnprocessableEntity, "unknown workflow input")
		return
	}
	contract, err := s.ensureInputContract(r.Context(), wf, ds, key, reference)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	uses := s.columnUses(wf, *contract, reference)
	if !reference {
		columns, err := s.selectedReferenceColumns(r.Context(), wf, req.References)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		uses = s.primaryColumnUses(wf, columns)
	}
	b := binding.MatchUses(*contract, ds, uses)
	if req.ColumnMappings != nil {
		b = binding.ReviewUses(*contract, ds, *req.ColumnMappings, uses)
	}
	writeJSON(w, http.StatusOK, b)
}

// ── Export ────────────────────────────────────────────────────────────────────

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DatasetID  string               `json:"datasetId"`
		OutputPath string               `json:"outputPath"`
		Target     domain.DatasetSource `json:"target"`
	}
	if err := readBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	target := req.Target
	if target.Type == "" {
		target.Type = domain.DatasetSourceFile
	}
	if target.FilePath == "" && req.OutputPath != "" {
		target.FilePath = req.OutputPath
	}
	if target.Type == domain.DatasetSourceFile && target.FilePath == "" {
		writeError(w, http.StatusBadRequest, "outputPath is required")
		return
	}
	// A SQLite target may name its file in the DSN instead.
	if hasDotDot(target.FilePath) || hasDotDot(target.DSN) {
		writeError(w, http.StatusBadRequest, dotDotRefused)
		return
	}
	if err := s.checkTarget(target); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.exportDataset(r.Context(), req.DatasetID, target); err != nil {
		s.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"outputPath": target.FilePath, "target": target})
}
