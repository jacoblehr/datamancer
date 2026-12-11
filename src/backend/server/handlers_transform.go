package server

import (
	"context"
	"errors"
	"net/http"

	"refinery/src/backend/binding"
	"refinery/src/backend/domain"
	"refinery/src/backend/duckdb"
	"refinery/src/backend/workflow"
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
	ds, err := s.bindingDataset(r.Context(), req.DatasetID)
	if err != nil {
		s.datasetError(w, err)
		return
	}
	if err := materializationShape(ds, rows); err != nil {
		s.datasetError(w, err)
		return
	}
	// The real transform runs over the whole snapshot; only the first rows of
	// input and result, and full-data counts, come back.
	diff, err := s.duckDB.Preview(r.Context(), ds, req.Spec, s.datasetResolver(r.Context()), rows, maxGoValueBytes)
	if errors.Is(err, duckdb.ErrPageTooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "preview page exceeds 16 MiB of cell values; preview fewer rows")
		return
	}
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			s.datasetError(w, err)
		} else {
			writeError(w, http.StatusBadRequest, err.Error())
		}
		return
	}
	writeJSON(w, http.StatusOK, diff)
}

func (s *Server) handleTransformCommit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DatasetID string               `json:"datasetId"`
		Spec      domain.TransformSpec `json:"spec"`
		StepID    string               `json:"stepId"`
	}
	if err := readBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	s.snapshotWork.RLock()
	defer s.snapshotWork.RUnlock()
	if err := r.Context().Err(); err != nil {
		s.datasetError(w, err)
		return
	}
	ds, err := s.bindingDataset(r.Context(), req.DatasetID)
	if err != nil {
		s.datasetError(w, err)
		return
	}
	newDS, err := s.applyDatasetTransform(r.Context(), ds, req.Spec)
	if err != nil {
		if errors.Is(err, errDatasetExecution) || errors.Is(err, errMaterializationLimit) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			s.datasetError(w, err)
		} else {
			writeError(w, http.StatusBadRequest, err.Error())
		}
		return
	}
	newDS.ProjectID = ds.ProjectID
	if err := s.persistDataset(newDS); err != nil {
		s.internalError(w, err)
		return
	}
	// Undo needs only metadata: the input's immutable snapshot is durable.
	s.storeSnapshot(req.DatasetID, req.StepID, ds)
	s.cacheDataset(newDS)
	writeJSON(w, http.StatusOK, datasetSummary(newDS))
}

func (s *Server) handleTransformRevert(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DatasetID string `json:"datasetId"`
		StepID    string `json:"stepId"`
	}
	if err := readBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	snapshot, ok := s.getSnapshot(req.DatasetID, req.StepID)
	if !ok {
		writeError(w, http.StatusGone, "no snapshot available — revert window may have expired")
		return
	}
	s.cacheDataset(snapshot)
	meta := *snapshot
	meta.Rows = nil
	writeJSON(w, http.StatusOK, &meta)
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
	}
	if err := readBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	wf, err := s.store.GetWorkflow(req.WorkflowID)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	ds, err := s.bindingDataset(r.Context(), req.DatasetID)
	if err != nil {
		s.datasetError(w, err)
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
	contract, err := s.ensureInputContract(wf, ds, key, reference)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	b := binding.Match(*contract, ds)
	if req.ColumnMappings != nil {
		b = binding.Review(*contract, ds, *req.ColumnMappings)
	}
	writeJSON(w, http.StatusOK, b)
}

// ── Export ────────────────────────────────────────────────────────────────────

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DatasetID  string               `json:"datasetId"`
		OutputPath string               `json:"outputPath"`
		Target     domain.DatasetSource `json:"target,omitempty"`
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
	if err := s.exportDataset(r.Context(), req.DatasetID, target); err != nil {
		s.datasetError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"outputPath": target.FilePath, "target": target})
}
