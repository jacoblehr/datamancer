package server

import (
	"encoding/json"
	"net/http"
	"time"

	"refinery/src/backend/domain"
	runtimepkg "refinery/src/backend/runtime"
)

// ── GET /workflows/{id}/graph ─────────────────────────────────────────────────

func (s *Server) handleGetWorkflowGraph(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	graph, err := s.graphSvc.GetGraph(r.Context(), id)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, graph)
}

// ── GET /workflows/{id}/graph/plan ────────────────────────────────────────────

func (s *Server) handlePlanWorkflow(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	plan, err := s.graphSvc.Plan(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

// ── POST /workflows/{id}/nodes ────────────────────────────────────────────────

func (s *Server) handleCreateNode(w http.ResponseWriter, r *http.Request) {
	workflowID := r.PathValue("id")

	var body struct {
		Type    domain.NodeType    `json:"type"`
		Name    string             `json:"name"`
		Runtime domain.RuntimeKind `json:"runtime"`
		SpecJSON json.RawMessage   `json:"specJson,omitempty"`
	}
	if err := readBody(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if body.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}

	n := &domain.Node{
		WorkflowID: workflowID,
		Type:       body.Type,
		Name:       body.Name,
		Runtime:    body.Runtime,
		SpecJSON:   body.SpecJSON,
		State:      domain.NodeStateDraft,
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	}
	if err := s.store.SaveNode(n); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, n)
}

// ── GET /nodes/{id} ───────────────────────────────────────────────────────────

func (s *Server) handleGetNode(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	n, err := s.store.GetNode(id)
	if err != nil {
		s.internalError(w, err)
		return
	}
	if n == nil {
		writeError(w, http.StatusNotFound, "node not found")
		return
	}
	writeJSON(w, http.StatusOK, n)
}

// ── PATCH /nodes/{id} ────────────────────────────────────────────────────────

func (s *Server) handlePatchNode(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	n, err := s.store.GetNode(id)
	if err != nil {
		s.internalError(w, err)
		return
	}
	if n == nil {
		writeError(w, http.StatusNotFound, "node not found")
		return
	}

	var body struct {
		Name     *string             `json:"name,omitempty"`
		State    *domain.NodeState   `json:"state,omitempty"`
		SpecJSON json.RawMessage     `json:"specJson,omitempty"`
	}
	if err := readBody(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if body.Name != nil {
		n.Name = *body.Name
	}
	if body.State != nil {
		n.State = *body.State
	}
	if body.SpecJSON != nil {
		n.SpecJSON = body.SpecJSON
	}

	if err := s.store.SaveNode(n); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, n)
}

// ── DELETE /nodes/{id} ───────────────────────────────────────────────────────

func (s *Server) handleDeleteNode(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.DeleteNode(id); err != nil {
		s.internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ── POST /nodes/{id}/validate ─────────────────────────────────────────────────

func (s *Server) handleValidateNode(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	n, err := s.store.GetNode(id)
	if err != nil {
		s.internalError(w, err)
		return
	}
	if n == nil {
		writeError(w, http.StatusNotFound, "node not found")
		return
	}

	adapter, ok := s.runtimeReg.Get(string(n.Runtime))
	if !ok {
		writeError(w, http.StatusUnprocessableEntity, "no runtime adapter for "+string(n.Runtime))
		return
	}

	result, err := adapter.Validate(r.Context(), &runtimepkg.ValidationRequest{Node: n})
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// ── POST /nodes/{id}/preview ──────────────────────────────────────────────────

func (s *Server) handlePreviewNode(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	n, err := s.store.GetNode(id)
	if err != nil {
		s.internalError(w, err)
		return
	}
	if n == nil {
		writeError(w, http.StatusNotFound, "node not found")
		return
	}

	adapter, ok := s.runtimeReg.Get(string(n.Runtime))
	if !ok {
		writeError(w, http.StatusUnprocessableEntity, "no runtime adapter for "+string(n.Runtime))
		return
	}

	result, err := adapter.Preview(r.Context(), &runtimepkg.PreviewRequest{Node: n, RowLimit: 100})
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// ── POST /nodes/{id}/execute ──────────────────────────────────────────────────

func (s *Server) handleExecuteNode(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	n, err := s.store.GetNode(id)
	if err != nil {
		s.internalError(w, err)
		return
	}
	if n == nil {
		writeError(w, http.StatusNotFound, "node not found")
		return
	}

	var body struct {
		RunID  string            `json:"runId"`
		Inputs map[string]string `json:"inputs,omitempty"`
	}
	if err := readBody(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	adapter, ok := s.runtimeReg.Get(string(n.Runtime))
	if !ok {
		writeError(w, http.StatusUnprocessableEntity, "no runtime adapter for "+string(n.Runtime))
		return
	}

	result, err := adapter.Execute(r.Context(), &runtimepkg.ExecutionRequest{
		RunID:  body.RunID,
		Node:   n,
		Inputs: body.Inputs,
	})
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// ── GET /runs/{id}/events ─────────────────────────────────────────────────────

func (s *Server) handleGetRunEvents(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	events, err := s.store.ListExecutionEvents(id)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, events)
}

// ── POST /workflows/{id}/nodes/{nodeId}/edges ─────────────────────────────────

func (s *Server) handleCreateEdge(w http.ResponseWriter, r *http.Request) {
	var body struct {
		FromNodeID string           `json:"fromNodeId"`
		ToNodeID   string           `json:"toNodeId"`
		Kind       domain.EdgeKind  `json:"kind"`
	}
	if err := readBody(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if body.FromNodeID == "" || body.ToNodeID == "" {
		writeError(w, http.StatusBadRequest, "fromNodeId and toNodeId are required")
		return
	}
	if body.Kind == "" {
		body.Kind = domain.EdgeKindData
	}

	if err := s.store.SaveEdge(body.FromNodeID, body.ToNodeID, body.Kind); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{
		"fromNodeId": body.FromNodeID,
		"toNodeId":   body.ToNodeID,
		"kind":       string(body.Kind),
	})
}

// ── DELETE /edges ─────────────────────────────────────────────────────────────

func (s *Server) handleDeleteEdge(w http.ResponseWriter, r *http.Request) {
	var body struct {
		FromNodeID string `json:"fromNodeId"`
		ToNodeID   string `json:"toNodeId"`
	}
	if err := readBody(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if body.FromNodeID == "" || body.ToNodeID == "" {
		writeError(w, http.StatusBadRequest, "fromNodeId and toNodeId are required")
		return
	}
	if err := s.store.DeleteEdge(body.FromNodeID, body.ToNodeID); err != nil {
		s.internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
