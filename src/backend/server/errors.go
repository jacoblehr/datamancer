package server

import (
	"context"
	"errors"
	"net/http"

	"datamancer/src/backend/duckdb"
	"datamancer/src/backend/store"
)

// writeErr reports a failed operation. Known failures map to their status
// with their message; anything else is an internal error, logged and
// reported generically.
func (s *Server) writeErr(w http.ResponseWriter, err error) {
	s.writeErrOr(w, err, http.StatusInternalServerError)
}

// writeInputErr is writeErr for operations whose unclassified failures come
// from the request itself (an invalid step, an unknown column, an unusable
// path): those are 400s carrying their message.
func (s *Server) writeInputErr(w http.ResponseWriter, err error) {
	s.writeErrOr(w, err, http.StatusBadRequest)
}

func (s *Server) writeErrOr(w http.ResponseWriter, err error, fallback int) {
	var problem workflowProblem
	var check *duckdb.CheckError
	switch {
	case errors.As(err, &problem):
		writeError(w, problem.status, problem.message)
	case errors.As(err, &check):
		// The data does not pass a rule: that is the caller's to fix.
		writeError(w, http.StatusUnprocessableEntity, check.Error())
	case errors.Is(err, errSnapshotBusy):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, errResultTooLarge), errors.Is(err, duckdb.ErrPageTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, err.Error())
	case errors.Is(err, context.DeadlineExceeded):
		writeError(w, http.StatusGatewayTimeout, "operation exceeded its time budget")
	case errors.Is(err, context.Canceled):
		writeError(w, http.StatusRequestTimeout, "operation cancelled")
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case fallback == http.StatusInternalServerError, errors.Is(err, errDatasetExecution):
		s.internalError(w, err)
	default:
		writeError(w, fallback, err.Error())
	}
}
