package server

import (
	"net/http"

	"datamancer/src/backend/domain"
)

// workflowProblem is a validation failure in a transactional recipe edit.
type workflowProblem struct {
	status  int
	message string
}

func (p workflowProblem) Error() string { return p.message }

// editRecipe runs a metadata-only edit after the handler has read and checked
// the request body. A nil workflow means an error response was already written.
func (s *Server) editRecipe(w http.ResponseWriter, r *http.Request, edit func(*domain.Workflow) error) *domain.Workflow {
	wf, err := s.store.EditWorkflow(r.Context(), r.PathValue("id"), func(wf *domain.Workflow) (bool, error) {
		return true, edit(wf)
	})
	if err != nil {
		s.writeErr(w, err)
		return nil
	}
	return wf
}
