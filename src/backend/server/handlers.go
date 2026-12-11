package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"

	"refinery/src/backend/binding"
	"refinery/src/backend/domain"
	"refinery/src/backend/dsl"
	"refinery/src/backend/importer"
	"refinery/src/backend/recipe"
	"refinery/src/backend/scheduler"
	"refinery/src/backend/store"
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
	s.mux.HandleFunc("PUT /datasets/{id}/rows/{rowIndex}", s.handleUpdateRow)
	s.mux.HandleFunc("DELETE /datasets/{id}", s.handleDeleteDataset)

	// Profile
	s.mux.HandleFunc("POST /profile/{id}", s.handleProfile)
	s.mux.HandleFunc("GET /profile/{id}", s.handleGetProfile)

	// Workflows
	s.mux.HandleFunc("GET /workflows", s.handleListWorkflows)
	s.mux.HandleFunc("POST /workflows", s.handleCreateWorkflow)
	s.mux.HandleFunc("POST /workflows/import", s.handleImportWorkflow)
	s.mux.HandleFunc("POST /workflows/{id}/export", s.handleExportWorkflow)
	s.mux.HandleFunc("GET /workflows/{id}", s.handleGetWorkflow)
	s.mux.HandleFunc("PUT /workflows/{id}", s.handleUpdateWorkflow)
	s.mux.HandleFunc("DELETE /workflows/{id}", s.handleDeleteWorkflow)

	// Steps (within a workflow)
	s.mux.HandleFunc("POST /workflows/{id}/steps", s.handleAddStep)
	s.mux.HandleFunc("PUT /workflows/{id}/steps/{stepId}", s.handleUpdateStep)
	s.mux.HandleFunc("DELETE /workflows/{id}/steps/{stepId}", s.handleRemoveStep)
	s.mux.HandleFunc("PUT /workflows/{id}/steps/{stepId}/position", s.handleReorderStep)

	// Workflow runs
	s.mux.HandleFunc("GET /workflows/{id}/runs", s.handleListRuns)

	// Recipe (YAML import/export)
	s.mux.HandleFunc("GET /workflows/{id}/recipe", s.handleGetRecipe)
	s.mux.HandleFunc("POST /workflows/{id}/recipe", s.handleImportRecipe)

	// Transform
	s.mux.HandleFunc("POST /transform/preview", s.handleTransformPreview)
	s.mux.HandleFunc("POST /transform/commit", s.handleTransformCommit)
	s.mux.HandleFunc("POST /transform/revert", s.handleTransformRevert)

	// Binding
	s.mux.HandleFunc("POST /bind", s.handleBind)

	// Export
	s.mux.HandleFunc("POST /export", s.handleExport)

	// Runs
	s.mux.HandleFunc("POST /workflows/{id}/run", s.handleRun)
	s.mux.HandleFunc("GET /runs/{id}", s.handleGetRun)
	s.mux.HandleFunc("POST /runs/{id}/cancel", s.handleCancelRun)

	// Projects
	s.mux.HandleFunc("GET /projects", s.handleListProjects)
	s.mux.HandleFunc("POST /projects", s.handleCreateProject)
	s.mux.HandleFunc("GET /projects/{id}", s.handleGetProject)
	s.mux.HandleFunc("PUT /projects/{id}", s.handleUpdateProject)
	s.mux.HandleFunc("DELETE /projects/{id}", s.handleDeleteProject)
	s.mux.HandleFunc("GET /projects/{id}/workflows", s.handleListProjectWorkflows)
	s.mux.HandleFunc("GET /projects/{id}/datasets", s.handleListProjectDatasets)

	// SQL utilities
	s.mux.HandleFunc("POST /sql/tables", s.handleSQLTables)

	// DSL expressions
	s.mux.HandleFunc("POST /expressions/validate", s.handleExprValidate)
	s.mux.HandleFunc("POST /expressions/preview", s.handleExprPreview)

	// WebSocket event stream
	s.mux.HandleFunc("GET /events", s.handleEvents)

	// Workflow graph (nodes, edges, planning)
	s.mux.HandleFunc("GET /workflows/{id}/graph", s.handleGetWorkflowGraph)
	s.mux.HandleFunc("GET /workflows/{id}/graph/plan", s.handlePlanWorkflow)
	s.mux.HandleFunc("POST /workflows/{id}/nodes", s.handleCreateNode)
	s.mux.HandleFunc("POST /workflows/{id}/edges", s.handleCreateEdge)

	// Individual node CRUD + runtime operations
	s.mux.HandleFunc("GET /nodes/{id}", s.handleGetNode)
	s.mux.HandleFunc("PATCH /nodes/{id}", s.handlePatchNode)
	s.mux.HandleFunc("DELETE /nodes/{id}", s.handleDeleteNode)
	s.mux.HandleFunc("POST /nodes/{id}/validate", s.handleValidateNode)
	s.mux.HandleFunc("POST /nodes/{id}/preview", s.handlePreviewNode)
	s.mux.HandleFunc("POST /nodes/{id}/execute", s.handleExecuteNode)

	// Edge delete
	s.mux.HandleFunc("DELETE /edges", s.handleDeleteEdge)

	// Execution event log
	s.mux.HandleFunc("GET /runs/{id}/events", s.handleGetRunEvents)
}

// ── Health ────────────────────────────────────────────────────────────────────

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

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
		if errors.Is(err, importer.ErrResourceLimit) || errors.Is(err, errMaterializationLimit) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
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

// ── Datasets ──────────────────────────────────────────────────────────────────

func (s *Server) handleGetDataset(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	summary, ok := s.getDatasetSummary(id)
	if ok {
		writeJSON(w, http.StatusOK, summary)
		return
	}
	// Not in memory — try to restore from persisted metadata.
	if err := s.restoreDataset(r.Context(), id); err != nil {
		s.datasetError(w, err)
		return
	}
	summary, ok = s.getDatasetSummary(id)
	if !ok {
		writeError(w, http.StatusNotFound, fmt.Sprintf("dataset %q not found", id))
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func (s *Server) handleDeleteDataset(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	// Accept delete even if not currently in memory (persisted but evicted).
	s.removeDataset(id)
	if err := s.store.DeleteDataset(id); err != nil {
		log.Printf("handleDeleteDataset: delete from store: %v", err)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleGetRows(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	q := r.URL.Query()
	offset, _ := strconv.Atoi(q.Get("offset"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 || limit > 1000 {
		limit = 100
	}

	rows, total, err := s.getDatasetPage(r.Context(), id, offset, limit)
	if err != nil {
		s.datasetError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, rowsResponse{
		Rows:   rows,
		Total:  total,
		Offset: offset,
		Limit:  limit,
	})
}

func (s *Server) handleUpdateRow(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	rowIndex, err := strconv.Atoi(r.PathValue("rowIndex"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "rowIndex must be a number")
		return
	}

	var req struct {
		Column string      `json:"column"`
		Value  interface{} `json:"value"`
	}
	if err := readBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if strings.TrimSpace(req.Column) == "" {
		writeError(w, http.StatusBadRequest, "column is required")
		return
	}

	var row domain.Row
	var summary domain.Dataset

	s.datasetMu.Lock()

	ds, ok := s.datasets[id]
	if !ok {
		s.datasetMu.Unlock()
		writeError(w, http.StatusNotFound, fmt.Sprintf("dataset %q not found", id))
		return
	}
	if rowIndex < 0 || rowIndex >= len(ds.Rows) {
		s.datasetMu.Unlock()
		writeError(w, http.StatusBadRequest, "rowIndex is out of range")
		return
	}
	colIndex := -1
	for i, col := range ds.Columns {
		if col.Name == req.Column {
			colIndex = i
			break
		}
	}
	if colIndex < 0 {
		s.datasetMu.Unlock()
		writeError(w, http.StatusBadRequest, fmt.Sprintf("column %q not found", req.Column))
		return
	}

	value := normalizeEditedValue(req.Value)
	if !sameEditedValue(ds.Rows[rowIndex][req.Column], value) {
		ds.Rows[rowIndex][req.Column] = value
		ds.Columns[colIndex] = summarizeColumn(req.Column, ds.Rows)
	}

	row = copyRow(ds.Rows[rowIndex])
	summary = datasetSummary(ds)
	s.datasetMu.Unlock()
	writeJSON(w, http.StatusOK, updateRowResponse{
		Dataset: summary,
		Row:     row,
	})
}

// ── Profile ───────────────────────────────────────────────────────────────────

func (s *Server) handleProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, err := s.profileDataset(r.Context(), id)
	if err != nil {
		s.datasetError(w, err)
		return
	}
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

type rowsResponse struct {
	Rows   []domain.Row `json:"rows"`
	Total  int64        `json:"total"`
	Offset int          `json:"offset"`
	Limit  int          `json:"limit"`
}

type updateRowResponse struct {
	Dataset domain.Dataset `json:"dataset"`
	Row     domain.Row     `json:"row"`
}

func normalizeEditedValue(v interface{}) interface{} {
	switch t := v.(type) {
	case string:
		if strings.TrimSpace(t) == "" {
			return nil
		}
		return t
	case []interface{}, map[string]interface{}:
		b, err := json.Marshal(t)
		if err != nil {
			return fmt.Sprint(t)
		}
		return string(b)
	default:
		return t
	}
}

func copyRow(row domain.Row) domain.Row {
	out := make(domain.Row, len(row))
	for k, v := range row {
		out[k] = v
	}
	return out
}

func copyRows(rows []domain.Row) []domain.Row {
	if len(rows) == 0 {
		return []domain.Row{}
	}
	out := make([]domain.Row, len(rows))
	for i, row := range rows {
		out[i] = copyRow(row)
	}
	return out
}

func (s *Server) getDatasetSummary(id string) (domain.Dataset, bool) {
	s.datasetMu.RLock()
	defer s.datasetMu.RUnlock()
	ds, ok := s.datasets[id]
	if !ok {
		return domain.Dataset{}, false
	}
	return datasetSummary(ds), true
}

func (s *Server) getDatasetPage(ctx context.Context, id string, offset, limit int) ([]domain.Row, int64, error) {
	meta, err := s.bindingDataset(ctx, id)
	if err != nil {
		return nil, 0, err
	}
	// Read immutable files directly: eviction of a shared view cannot invalidate
	// an in-flight query or make undo return a metadata-only empty table.
	if meta.SnapshotPath != "" && s.duckDB != nil {
		if err := materializationShape(meta, limit); err != nil {
			return nil, 0, err
		}
		size, err := s.duckDB.SnapshotPageValueBytes(ctx, meta.SnapshotPath, meta.Columns, offset, limit)
		if err != nil {
			return nil, 0, err
		}
		if size > maxGoValueBytes {
			return nil, 0, fmt.Errorf("%w: page exceeds 16 MiB; request fewer rows", errMaterializationLimit)
		}
		rows, err := s.duckDB.PageSnapshotRows(ctx, meta.SnapshotPath, offset, limit)
		if err != nil {
			return nil, 0, err
		}
		if err := materializedBytes(rows); err != nil {
			return nil, 0, err
		}
		return rows, meta.RowCount, nil
	}
	s.datasetMu.RLock()
	defer s.datasetMu.RUnlock()
	ds, ok := s.datasets[id]
	if !ok {
		return nil, 0, store.ErrDatasetNotFound
	}
	rows := ds.Page(offset, limit)
	if err := materializedBytes(rows); err != nil {
		return nil, 0, err
	}
	return copyRows(rows), ds.RowCount, nil
}

func datasetSummary(ds *domain.Dataset) domain.Dataset {
	summary := *ds
	summary.Rows = nil
	summary.Columns = copyColumns(ds.Columns)
	if ds.Meta != nil {
		summary.Meta = make(map[string]string, len(ds.Meta))
		for k, v := range ds.Meta {
			summary.Meta[k] = v
		}
	}
	return summary
}

func copyColumns(columns []domain.Column) []domain.Column {
	if len(columns) == 0 {
		return nil
	}
	out := make([]domain.Column, len(columns))
	for i, col := range columns {
		out[i] = col
		if col.SampleValues != nil {
			out[i].SampleValues = append([]string(nil), col.SampleValues...)
		}
	}
	return out
}

func sameEditedValue(a, b interface{}) bool {
	if a == nil || a == "" {
		return b == nil || b == ""
	}
	if b == nil || b == "" {
		return false
	}
	return reflect.DeepEqual(a, b)
}

func summarizeColumn(name string, rows []domain.Row) domain.Column {
	col := domain.Column{Name: name}
	uniqueVals := make(map[string]struct{})
	sampleVals := make(map[string]struct{}, 5)
	typ := domain.ColumnTypeUnknown

	for _, row := range rows {
		v := row[name]
		if v == nil || v == "" {
			col.NullCount++
			continue
		}
		s := fmt.Sprint(v)
		uniqueVals[s] = struct{}{}
		if len(col.SampleValues) < 5 {
			if _, ok := sampleVals[s]; !ok {
				sampleVals[s] = struct{}{}
				col.SampleValues = append(col.SampleValues, s)
			}
		}
		typ = mergeColumnTypes(typ, inferEditedValueType(v))
	}

	col.UniqueCount = int64(len(uniqueVals))
	col.Type = typ
	return col
}

func mergeColumnTypes(current, next domain.ColumnType) domain.ColumnType {
	if next == domain.ColumnTypeUnknown {
		return current
	}
	if current == domain.ColumnTypeUnknown || current == next {
		return next
	}
	if (current == domain.ColumnTypeInteger && next == domain.ColumnTypeFloat) ||
		(current == domain.ColumnTypeFloat && next == domain.ColumnTypeInteger) {
		return domain.ColumnTypeFloat
	}
	return domain.ColumnTypeString
}

func inferEditedValueType(v interface{}) domain.ColumnType {
	switch t := v.(type) {
	case bool:
		return domain.ColumnTypeBoolean
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return domain.ColumnTypeInteger
	case float32:
		return domain.ColumnTypeFloat
	case float64:
		if t == float64(int64(t)) {
			return domain.ColumnTypeInteger
		}
		return domain.ColumnTypeFloat
	case time.Time:
		return domain.ColumnTypeDate
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return domain.ColumnTypeUnknown
		}
		if isEditedBoolString(s) {
			return domain.ColumnTypeBoolean
		}
		if _, err := strconv.ParseInt(s, 10, 64); err == nil {
			return domain.ColumnTypeInteger
		}
		if _, err := strconv.ParseFloat(s, 64); err == nil {
			return domain.ColumnTypeFloat
		}
		if isEditedDateString(s) {
			return domain.ColumnTypeDate
		}
		if (strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[")) && json.Valid([]byte(s)) {
			return domain.ColumnTypeJSON
		}
		return domain.ColumnTypeString
	default:
		return domain.ColumnTypeString
	}
}

func isEditedBoolString(s string) bool {
	switch strings.ToLower(s) {
	case "true", "false", "t", "f", "yes", "no":
		return true
	default:
		return false
	}
}

func isEditedDateString(s string) bool {
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02",
		"2006-01-02 15:04:05",
		"01/02/2006",
		"02/01/2006",
	}
	for _, layout := range layouts {
		if _, err := time.Parse(layout, s); err == nil {
			return true
		}
	}
	return false
}

// ── Workflows ─────────────────────────────────────────────────────────────────

func (s *Server) handleListWorkflows(w http.ResponseWriter, r *http.Request) {
	wfs, err := s.store.ListWorkflows()
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, wfs)
}

func (s *Server) handleCreateWorkflow(w http.ResponseWriter, r *http.Request) {
	var wf domain.Workflow
	if err := readBody(w, r, &wf); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	wf.ID = uuid.New().String()
	wf.Version = 1
	if err := s.store.SaveWorkflow(&wf); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, wf)
}

func (s *Server) handleImportWorkflow(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FilePath string `json:"filePath"`
	}
	if err := readBody(w, r, &req); err != nil || req.FilePath == "" {
		writeError(w, http.StatusBadRequest, "filePath is required")
		return
	}
	data, err := os.ReadFile(req.FilePath)
	if err != nil {
		writeError(w, http.StatusBadRequest, "could not read file: "+err.Error())
		return
	}
	var wf domain.Workflow
	if err := json.Unmarshal(data, &wf); err != nil {
		writeError(w, http.StatusBadRequest, "invalid workflow JSON: "+err.Error())
		return
	}
	// Assign a fresh ID to avoid collisions with the original workflow.
	wf.ID = uuid.New().String()
	wf.CreatedAt = time.Now()
	wf.UpdatedAt = time.Now()
	if err := s.store.SaveWorkflow(&wf); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, wf)
}

func (s *Server) handleExportWorkflow(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OutputPath string `json:"outputPath"`
	}
	if err := readBody(w, r, &req); err != nil || req.OutputPath == "" {
		writeError(w, http.StatusBadRequest, "outputPath is required")
		return
	}
	wf, err := s.store.GetWorkflow(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "workflow not found")
		return
	}
	data, err := json.MarshalIndent(wf, "", "  ")
	if err != nil {
		s.internalError(w, err)
		return
	}
	if err := os.WriteFile(req.OutputPath, data, 0o644); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"outputPath": req.OutputPath})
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
	if err := readBody(w, r, existing); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	existing.ID = id
	existing.Version++
	if err := s.store.SaveWorkflow(existing); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, existing)
}

func (s *Server) handleDeleteWorkflow(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteWorkflow(r.PathValue("id")); err != nil {
		s.internalError(w, err)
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
	if err := readBody(w, r, &step); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	step.ID = uuid.New().String()
	step.Enabled = true
	step.Position = len(wf.Steps)
	wf.Steps = append(wf.Steps, step)
	wf.Version++
	if err := s.store.SaveWorkflow(wf); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, step)
}

func (s *Server) handleUpdateStep(w http.ResponseWriter, r *http.Request) {
	wf, err := s.store.GetWorkflow(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	stepID := r.PathValue("stepId")
	var patch struct {
		Enabled *bool                  `json:"enabled"`
		Name    string                 `json:"name"`
		Config  map[string]interface{} `json:"config"`
	}
	if err := readBody(w, r, &patch); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	found := false
	for i, st := range wf.Steps {
		if st.ID == stepID {
			if patch.Enabled != nil {
				wf.Steps[i].Enabled = *patch.Enabled
			}
			if patch.Name != "" {
				wf.Steps[i].Name = patch.Name
			}
			if patch.Config != nil {
				wf.Steps[i].Config = patch.Config
			}
			found = true
			break
		}
	}
	if !found {
		writeError(w, http.StatusNotFound, "step not found")
		return
	}
	wf.Version++
	if err := s.store.SaveWorkflow(wf); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, wf)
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
		s.internalError(w, err)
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
	if err := readBody(w, r, &req); err != nil {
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
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, wf)
}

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
	ds, err := s.loadDataset(r.Context(), req.DatasetID, rows)
	if err != nil {
		s.datasetError(w, err)
		return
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
		DatasetID string               `json:"datasetId"`
		Spec      domain.TransformSpec `json:"spec"`
		StepID    string               `json:"stepId"`
	}
	if err := readBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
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
	// Disk-backed undo needs only metadata; the immutable snapshot is durable.
	// In-memory datasets still need their bounded private row copy.
	if ds.SnapshotPath == "" {
		ds, err = s.loadDataset(r.Context(), ds.ID, 0)
		if err != nil {
			s.datasetError(w, err)
			return
		}
	}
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
	contract, err := s.ensureInputContract(wf, ds, "main")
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

// ── Runs ──────────────────────────────────────────────────────────────────────

func (s *Server) handleRun(w http.ResponseWriter, r *http.Request) {
	wfID := r.PathValue("id")
	wf, err := s.store.GetWorkflow(wfID)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	var req struct {
		InputFiles map[string]string    `json:"inputFiles"` // contractID → file path or dataset ID
		Binding    *domain.InputBinding `json:"binding,omitempty"`
	}
	if err := readBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}

	run := &domain.Run{
		ID:         uuid.New().String(),
		WorkflowID: wf.ID,
		Status:     domain.RunStatusRunning,
		Phase:      domain.RunPhaseParse,
		InputFiles: req.InputFiles,
		Binding:    req.Binding,
		StartedAt:  time.Now(),
	}
	if err := s.store.SaveRun(run); err != nil {
		s.internalError(w, err)
		return
	}

	// Snapshot the response before the worker can mutate the run.
	accepted := *run
	// Execute asynchronously via scheduler.
	if _, err := s.sched.Submit(
		scheduler.QueueLocalTransform,
		func(ctx context.Context) error {
			return s.executeRun(ctx, run, wf)
		},
		scheduler.WithIDs(run.ID, wf.ID, ""),
	); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, &accepted)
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
func (s *Server) executeRun(ctx context.Context, run *domain.Run, wf *domain.Workflow) error {
	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()
	now := time.Now()

	// Multi-input execution needs an explicit merge model. Never silently choose
	// an arbitrary input from Go map iteration order.
	if len(run.InputFiles) != 1 {
		err := errors.New("workflow runs currently require exactly one input")
		s.failRun(run, err.Error())
		return err
	}

	if _, err := s.compileRun(wf); err != nil {
		s.failRun(run, err.Error())
		return err
	}
	run.Phase = domain.RunPhaseValidate
	current, err := s.prepareRunInput(ctx, run, wf)
	if err != nil {
		if ctx.Err() != nil {
			s.cancelRun(run, "cancelled")
		} else {
			s.failRun(run, err.Error())
		}
		return err
	}
	// Establishing a first contract can refresh the workflow from storage.
	// Compile the whole refreshed plan before publishing any derived dataset.
	plan, err := s.compileRun(wf)
	if err != nil {
		s.failRun(run, err.Error())
		return err
	}
	rowsIn := current.RowCount
	if err := s.persistDataset(current); err != nil {
		s.failRun(run, err.Error())
		return err
	}
	s.cacheDataset(current)
	run.Phase = domain.RunPhaseExecute
	for _, planned := range plan {
		if ctx.Err() != nil {
			s.cancelRun(run, "cancelled")
			return ctx.Err()
		}
		newDS, err := s.applyDatasetTransform(ctx, current, planned.Spec)
		if err != nil {
			if ctx.Err() != nil {
				s.cancelRun(run, "cancelled or time budget exceeded")
			} else {
				s.failRun(run, fmt.Sprintf("step %q: %s", planned.Step.Name, err))
			}
			return fmt.Errorf("step %q: %w", planned.Step.Name, err)
		}
		newDS.ProjectID = wf.ProjectID
		if err := s.persistDataset(newDS); err != nil {
			s.failRun(run, err.Error())
			return err
		}
		s.cacheDataset(newDS)
		current = newDS
	}
	current.ProjectID = wf.ProjectID
	if err := ctx.Err(); err != nil {
		s.cancelRun(run, "cancelled")
		return err
	}
	if err := s.persistDataset(current); err != nil {
		s.failRun(run, err.Error())
		return err
	}
	s.cacheDataset(current)

	// Record output
	finish := time.Now()
	run.Status = domain.RunStatusSucceeded
	run.Phase = domain.RunPhasePublish
	run.FinishedAt = &finish
	run.Metrics = domain.RunMetrics{
		RowsIn:   rowsIn,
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

	if err := s.store.SaveRun(run); err != nil {
		s.failRun(run, err.Error())
		return err
	}
	return nil
}

func (s *Server) failRun(run *domain.Run, msg string) {
	now := time.Now()
	run.Status = domain.RunStatusFailed
	run.Error = msg
	run.FinishedAt = &now
	_ = s.store.SaveRun(run)
}

func (s *Server) cancelRun(run *domain.Run, msg string) {
	now := time.Now()
	run.Status = domain.RunStatusCancelled
	run.Error = msg
	run.FinishedAt = &now
	_ = s.store.SaveRun(run)
}

func (s *Server) resolveRunInput(input string) (*domain.Dataset, error) {
	return s.resolveRunInputContext(context.Background(), input)
}

func (s *Server) resolveRunInputContext(ctx context.Context, input string) (*domain.Dataset, error) {
	if _, ok := s.getDataset(input); ok {
		return s.loadDataset(ctx, input, 0)
	}
	if s.store != nil {
		if _, err := s.store.GetDataset(input); err == nil {
			return s.loadDataset(ctx, input, 0)
		} else if !errors.Is(err, store.ErrDatasetNotFound) {
			return nil, err
		}
	}
	ds, err := s.importDataset(ctx, domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: input}, "")
	if err != nil {
		return nil, fmt.Errorf("import %q: %w", input, err)
	}
	return s.loadDataset(ctx, ds.ID, 0)
}

// ── Workflow runs list ────────────────────────────────────────────────────────

func (s *Server) handleListRuns(w http.ResponseWriter, r *http.Request) {
	runs, err := s.store.ListRuns(r.PathValue("id"))
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, runs)
}

// ── Run cancel ────────────────────────────────────────────────────────────────

func (s *Server) handleCancelRun(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	run, err := s.store.GetRun(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if run.Status != domain.RunStatusRunning {
		writeError(w, http.StatusConflict, "run is not in running state")
		return
	}
	if !s.sched.CancelByRun(id) {
		writeError(w, http.StatusConflict, "run is not scheduled")
		return
	}
	s.cancelRun(run, "cancelled")
	writeJSON(w, http.StatusOK, run)
}

// ── Recipe ────────────────────────────────────────────────────────────────────

func (s *Server) handleGetRecipe(w http.ResponseWriter, r *http.Request) {
	wf, err := s.store.GetWorkflow(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	yaml, err := recipe.Marshal(wf)
	if err != nil {
		s.internalError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/yaml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(yaml))
}

func (s *Server) handleImportRecipe(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // 1 MiB limit
	body, err := io.ReadAll(r.Body)
	defer r.Body.Close()
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read body")
		return
	}
	wf, err := recipe.Unmarshal(string(body))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	// Assign IDs and merge into the existing workflow if one exists.
	existingID := r.PathValue("id")
	existing, lookupErr := s.store.GetWorkflow(existingID)
	if lookupErr == nil {
		wf.ID = existing.ID
		wf.Version = existing.Version + 1
	} else {
		wf.ID = uuid.New().String()
		wf.Version = 1
	}
	if err := s.store.SaveWorkflow(wf); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, wf)
}

// ── Projects ──────────────────────────────────────────────────────────────────

func (s *Server) handleListProjects(w http.ResponseWriter, r *http.Request) {
	projects, err := s.store.ListProjects()
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, projects)
}

func (s *Server) handleCreateProject(w http.ResponseWriter, r *http.Request) {
	var p domain.Project
	if err := readBody(w, r, &p); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if p.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	p.ID = uuid.New().String()
	p.CreatedAt = time.Now()
	p.UpdatedAt = p.CreatedAt
	if err := s.store.SaveProject(&p); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleGetProject(w http.ResponseWriter, r *http.Request) {
	p, err := s.store.GetProject(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleUpdateProject(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	existing, err := s.store.GetProject(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	var patch struct {
		Name      string `json:"name"`
		Directory string `json:"directory"`
	}
	if err := readBody(w, r, &patch); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if patch.Name != "" {
		existing.Name = patch.Name
	}
	if patch.Directory != "" {
		existing.Directory = patch.Directory
	}
	if err := s.store.SaveProject(existing); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, existing)
}

func (s *Server) handleDeleteProject(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.DeleteProject(id); err != nil {
		s.internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListProjectWorkflows(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	wfs, err := s.store.ListWorkflowsByProject(id)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, wfs)
}

func (s *Server) handleListProjectDatasets(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	// Load persisted dataset metadata from the store.
	stored, err := s.store.ListDatasetsByProject(projectID)
	if err != nil {
		s.internalError(w, err)
		return
	}
	// Merge with any in-memory datasets for this project that may not be
	// persisted yet (edge case during the same session).
	seen := make(map[string]struct{}, len(stored))
	for _, ds := range stored {
		seen[ds.ID] = struct{}{}
	}
	s.datasetMu.RLock()
	for _, ds := range s.datasets {
		if ds.ProjectID == projectID {
			if _, ok := seen[ds.ID]; !ok {
				summary := *ds
				summary.Rows = nil
				stored = append(stored, &summary)
			}
		}
	}
	s.datasetMu.RUnlock()

	writeJSON(w, http.StatusOK, stored)
}

// ── DSL expressions ───────────────────────────────────────────────────────────

func (s *Server) handleExprValidate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Expression string `json:"expression"`
	}
	if err := readBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	expr, err := dsl.Parse(req.Expression)
	var parseErrors []string
	if err != nil {
		parseErrors = []string{err.Error()}
	} else {
		parseErrors = dsl.ValidateExpr(expr)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"valid":  len(parseErrors) == 0,
		"errors": parseErrors,
	})
}

func (s *Server) handleExprPreview(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Expression string                 `json:"expression"`
		Row        map[string]interface{} `json:"row"`
	}
	if err := readBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	expr, err := dsl.Parse(req.Expression)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	result, err := dsl.EvalRow(expr, req.Row)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"result": result})
}

// ── WebSocket events ──────────────────────────────────────────────────────────

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	s.hub.ServeHTTP(w, r)
}
