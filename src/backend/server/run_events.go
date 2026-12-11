package server

import "net/http"

// handleGetRunEvents returns the persisted execution event log for a run.
func (s *Server) handleGetRunEvents(w http.ResponseWriter, r *http.Request) {
	events, err := s.store.ListExecutionEvents(r.PathValue("id"))
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, events)
}
