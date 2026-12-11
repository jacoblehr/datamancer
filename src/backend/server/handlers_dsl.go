package server

import (
	"net/http"

	"refinery/src/backend/dsl"
)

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
