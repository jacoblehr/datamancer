package server

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"refinery/src/backend/binding"
	"refinery/src/backend/domain"
	"refinery/src/backend/exporter"
	"refinery/src/backend/importer"
	"refinery/src/backend/profiler"
	"refinery/src/backend/transform"

	"github.com/google/uuid"
)

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /health", s.handleHealth)

	// Import
	s.mux.HandleFunc("POST /import", s.handleImport)

	// Datasets
	s.mux.HandleFunc("GET /datasets/{id}", s.handleGetDataset)
	s.mux.HandleFunc("GET /datasets/{id}/rows", s.handleGetRows)

	// Profile
	s.mux.HandleFunc("POST /profile/{id}", s.handleProfile)
	s.mux.HandleFunc("GET /profile/{id}", s.handleGetProfile)

	// Workflows
	s.mux.HandleFunc("GET /workflows", s.handleListWorkflows)
	s.mux.HandleFunc("POST /workflows", s.handleCreateWorkflow)
	s.mux.HandleFunc("GET /workflows/{id}", s.handleGetWorkflow)
	s.mux.HandleFunc("PUT /workflows/{id}", s.handleUpdateWorkflow)
	s.mux.HandleFunc("DELETE /workflows/{id}", s.handleDeleteWorkflow)

	// Steps (within a workflow)
	s.mux.HandleFunc("POST /workflows/{id}/steps", s.handleAddStep)
	s.mux.HandleFunc("DELETE /workflows/{id}/steps/{stepId}", s.handleRemoveStep)
	s.mux.HandleFunc("PUT /workflows/{id}/steps/{stepId}/position", s.handleReorderStep)

	// Transform
	s.mux.HandleFunc("POST /transform/preview", s.handleTransformPreview)
	s.mux.HandleFunc("POST /transform/commit", s.handleTransformCommit)

	// Binding
	s.mux.HandleFunc("POST /bind", s.handleBind)

	// Export
	s.mux.HandleFunc("POST /export", s.handleExport)

	// Runs
	s.mux.HandleFunc("POST /workflows/{id}/run", s.handleRun)
	s.mux.HandleFunc("GET /runs/{id}", s.handleGetRun)
}

// ── Health ────────────────────────────────────────────────────────────────────

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// ── Import ────────────────────────────────────────────────────────────────────

func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FilePath string `json:"filePath"`
	}
	if err := readBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.FilePath == "" {
		writeError(w, http.StatusBadRequest, "filePath is required")
		return
	}

	ds, err := importer.Import(req.FilePath)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	s.datasets[ds.ID] = ds
	writeJSON(w, http.StatusOK, ds)
}

// ── Datasets ──────────────────────────────────────────────────────────────────

func (s *Server) handleGetDataset(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ds, ok := s.datasets[id].(*domain.Dataset)
	if !ok {
		writeError(w, http.StatusNotFound, fmt.Sprintf("dataset %q not found", id))
		return
	}
	// Return without rows for efficiency
	summary := *ds
	summary.Rows = nil
	writeJSON(w, http.StatusOK, summary)
}

func (s *Server) handleGetRows(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ds, ok := s.datasets[id].(*domain.Dataset)
	if !ok {
		writeError(w, http.StatusNotFound, fmt.Sprintf("dataset %q not found", id))
		return
	}

	q := r.URL.Query()
	offset, _ := strconv.Atoi(q.Get("offset"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 1000 {
		limit = 100
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"rows":     ds.Page(offset, limit),
		"total":    ds.RowCount,
		"offset":   offset,
		"limit":    limit,
	})
}

// ── Profile ───────────────────────────────────────────────────────────────────

func (s *Server) handleProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ds, ok := s.datasets[id].(*domain.Dataset)
	if !ok {
		writeError(w, http.StatusNotFound, fmt.Sprintf("dataset %q not found", id))
		return
	}

	p := profiler.Profile(ds)
	if err := s.store.SaveProfile(p); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save profile")
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleGetProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, err := s.store.GetProfile(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// ── Workflows ─────────────────────────────────────────────────────────────────

func (s *Server) handleListWorkflows(w http.ResponseWriter, r *http.Request) {
	wfs, err := s.store.ListWorkflows()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, wfs)
}

func (s *Server) handleCreateWorkflow(w http.ResponseWriter, r *http.Request) {
	var wf domain.Workflow
	if err := readBody(r, &wf); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	wf.ID = uuid.New().String()
	wf.Version = 1
	if err := s.store.SaveWorkflow(&wf); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, wf)
}

func (s *Server) handleGetWorkflow(w http.ResponseWriter, r *http.Request) {
	wf, err := s.store.GetWorkflow(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, wf)
}

func (s *Server) handleUpdateWorkflow(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	existing, err := s.store.GetWorkflow(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if err := readBody(r, existing); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	existing.ID = id
	existing.Version++
	if err := s.store.SaveWorkflow(existing); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, existing)
}

func (s *Server) handleDeleteWorkflow(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteWorkflow(r.PathValue("id")); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ── Steps ─────────────────────────────────────────────────────────────────────

func (s *Server) handleAddStep(w http.ResponseWriter, r *http.Request) {
	wf, err := s.store.GetWorkflow(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	var step domain.WorkflowStep
	if err := readBody(r, &step); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	step.ID = uuid.New().String()
	step.Enabled = true
	step.Position = len(wf.Steps)
	wf.Steps = append(wf.Steps, step)
	wf.Version++
	if err := s.store.SaveWorkflow(wf); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, step)
}

func (s *Server) handleRemoveStep(w http.ResponseWriter, r *http.Request) {
	wf, err := s.store.GetWorkflow(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	stepID := r.PathValue("stepId")
	filtered := wf.Steps[:0]
	for _, st := range wf.Steps {
		if st.ID != stepID {
			filtered = append(filtered, st)
		}
	}
	wf.Steps = filtered
	wf.Version++
	if err := s.store.SaveWorkflow(wf); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleReorderStep(w http.ResponseWriter, r *http.Request) {
	wf, err := s.store.GetWorkflow(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	var req struct {
		Position int `json:"position"`
	}
	if err := readBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	stepID := r.PathValue("stepId")
	idx := -1
	for i, st := range wf.Steps {
		if st.ID == stepID {
			idx = i
			break
		}
	}
	if idx < 0 {
		writeError(w, http.StatusNotFound, "step not found")
		return
	}
	step := wf.Steps[idx]
	wf.Steps = append(wf.Steps[:idx], wf.Steps[idx+1:]...)
	pos := req.Position
	if pos < 0 {
		pos = 0
	}
	if pos > len(wf.Steps) {
		pos = len(wf.Steps)
	}
	wf.Steps = append(wf.Steps[:pos], append([]domain.WorkflowStep{step}, wf.Steps[pos:]...)...)
	for i := range wf.Steps {
		wf.Steps[i].Position = i
	}
	wf.Version++
	if err := s.store.SaveWorkflow(wf); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, wf)
}

// ── Transform ─────────────────────────────────────────────────────────────────

func (s *Server) handleTransformPreview(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DatasetID   string              `json:"datasetId"`
		Spec        domain.TransformSpec `json:"spec"`
		PreviewRows int                 `json:"previewRows"`
	}
	if err := readBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	ds, ok := s.datasets[req.DatasetID].(*domain.Dataset)
	if !ok {
		writeError(w, http.StatusNotFound, "dataset not found")
		return
	}
	rows := req.PreviewRows
	if rows <= 0 {
		rows = 100
	}
	diff, err := transform.Preview(ds, req.Spec, rows)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, diff)
}

func (s *Server) handleTransformCommit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DatasetID string              `json:"datasetId"`
		Spec      domain.TransformSpec `json:"spec"`
		StepID    string              `json:"stepId"`
	}
	if err := readBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	ds, ok := s.datasets[req.DatasetID].(*domain.Dataset)
	if !ok {
		writeError(w, http.StatusNotFound, "dataset not found")
		return
	}
	newDS, err := transform.Apply(ds, req.Spec)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.datasets[newDS.ID] = newDS
	writeJSON(w, http.StatusOK, newDS)
}

// ── Binding ───────────────────────────────────────────────────────────────────

func (s *Server) handleBind(w http.ResponseWriter, r *http.Request) {
	var req struct {
		WorkflowID string `json:"workflowId"`
		DatasetID  string `json:"datasetId"`
	}
	if err := readBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	wf, err := s.store.GetWorkflow(req.WorkflowID)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	ds, ok := s.datasets[req.DatasetID].(*domain.Dataset)
	if !ok {
		writeError(w, http.StatusNotFound, "dataset not found")
		return
	}
	if len(wf.InputContracts) == 0 {
		writeError(w, http.StatusBadRequest, "workflow has no input contracts")
		return
	}
	b := binding.Match(wf.InputContracts[0], ds)
	writeJSON(w, http.StatusOK, b)
}

// ── Export ────────────────────────────────────────────────────────────────────

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DatasetID  string `json:"datasetId"`
		OutputPath string `json:"outputPath"`
	}
	if err := readBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	ds, ok := s.datasets[req.DatasetID].(*domain.Dataset)
	if !ok {
		writeError(w, http.StatusNotFound, "dataset not found")
		return
	}
	if err := exporter.Export(ds, req.OutputPath); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"outputPath": req.OutputPath})
}

// ── Runs ──────────────────────────────────────────────────────────────────────

func (s *Server) handleRun(w http.ResponseWriter, r *http.Request) {
	wfID := r.PathValue("id")
	wf, err := s.store.GetWorkflow(wfID)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	var req struct {
		InputFiles map[string]string `json:"inputFiles"` // contractID → file path
	}
	if err := readBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}

	run := &domain.Run{
		ID:         uuid.New().String(),
		WorkflowID: wf.ID,
		Status:     domain.RunStatusRunning,
		Phase:      domain.RunPhaseParse,
		InputFiles: req.InputFiles,
		StartedAt:  time.Now(),
	}
	if err := s.store.SaveRun(run); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// Execute asynchronously.
	go s.executeRun(run, wf)
	writeJSON(w, http.StatusAccepted, run)
}

func (s *Server) handleGetRun(w http.ResponseWriter, r *http.Request) {
	run, err := s.store.GetRun(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, run)
}

// executeRun runs the workflow steps sequentially and updates the run record.
func (s *Server) executeRun(run *domain.Run, wf *domain.Workflow) {
	now := time.Now()

	// Import input files
	inputDatasets := make(map[string]*domain.Dataset)
	for contractID, filePath := range run.InputFiles {
		ds, err := importer.Import(filePath)
		if err != nil {
			s.failRun(run, fmt.Sprintf("import %q: %s", filePath, err))
			return
		}
		s.datasets[ds.ID] = ds
		inputDatasets[contractID] = ds
	}

	// Use first available dataset as working dataset
	var current *domain.Dataset
	for _, ds := range inputDatasets {
		current = ds
		break
	}
	if current == nil {
		s.failRun(run, "no input datasets")
		return
	}

	run.Phase = domain.RunPhaseExecute

	// Apply enabled transform steps
	for _, step := range wf.Steps {
		if !step.Enabled || step.Type != domain.StepTypeTransform {
			continue
		}
		spec := domain.TransformSpec{}
		if col, ok := step.Config["column"].(string); ok {
			spec.Column = col
		}
		if op, ok := step.Config["op"].(string); ok {
			spec.Op = domain.TransformOp(op)
		}
		if params, ok := step.Config["params"].(map[string]interface{}); ok {
			spec.Params = params
		}
		newDS, err := transform.Apply(current, spec)
		if err != nil {
			s.failRun(run, fmt.Sprintf("step %q: %s", step.Name, err))
			return
		}
		s.datasets[newDS.ID] = newDS
		current = newDS
	}

	// Record output
	finish := time.Now()
	run.Status = domain.RunStatusSucceeded
	run.Phase = domain.RunPhasePublish
	run.FinishedAt = &finish
	run.Metrics = domain.RunMetrics{
		RowsIn:   int64(len(inputDatasets) * int(current.RowCount)),
		RowsOut:  current.RowCount,
		Duration: finish.Sub(now),
	}

	// Surface the output dataset ID via artifacts
	run.Artifacts = append(run.Artifacts, domain.Artifact{
		ID:        uuid.New().String(),
		RunID:     run.ID,
		Type:      domain.ArtifactTypeTable,
		Name:      current.Name,
		CreatedAt: finish,
		Meta:      map[string]interface{}{"datasetId": current.ID},
	})

	_ = s.store.SaveRun(run)
}

func (s *Server) failRun(run *domain.Run, msg string) {
	now := time.Now()
	run.Status = domain.RunStatusFailed
	run.Error = msg
	run.FinishedAt = &now
	_ = s.store.SaveRun(run)
}

// Silence unused import linter for strings (used in step processing above).
var _ = strings.Contains
