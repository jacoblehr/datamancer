package server

import (
	"net/http"
	"strconv"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/duckdb"
)

func checkFailure(step domain.WorkflowStep, datasetID string, spec domain.TransformSpec, summary string) *domain.RunCheckFailure {
	check, _ := spec.Params["check"].(string)
	failure := &domain.RunCheckFailure{StepID: step.ID, StepName: step.Name, SnapshotID: datasetID, Check: check, Summary: summary}
	if spec.Op == domain.OpJoin {
		// The join refused a reference that repeats a key.
		failure.Check = "unique_reference"
		failure.Columns = duckdb.JoinKeys(spec)
		return failure
	}
	if check == "not_null" || check == "nonblank" {
		if col, ok := spec.Params["column"].(string); ok {
			failure.Columns = []string{col}
		}
	} else if check == "unique" {
		switch keys := spec.Params["columns"].(type) {
		case []string:
			failure.Columns = keys
		case []any:
			for _, key := range keys {
				if col, ok := key.(string); ok {
					failure.Columns = append(failure.Columns, col)
				}
			}
		}
	}
	return failure
}

func (s *Server) handleCheckSample(w http.ResponseWriter, r *http.Request) {
	s.snapshotWork.RLock()
	defer s.snapshotWork.RUnlock()
	run, err := s.store.GetRun(r.PathValue("id"))
	if err != nil || run.CheckFailure == nil {
		writeError(w, http.StatusNotFound, "no failed check recorded for this run")
		return
	}
	ds, err := s.store.GetDataset(run.CheckFailure.SnapshotID)
	if err != nil || ds.SnapshotPath == "" {
		writeError(w, http.StatusNotFound, "the check snapshot is unavailable")
		return
	}
	// Pages default to 10 rows (the original size) and never exceed 100.
	offset, limit := int64(0), 10
	if v, err := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64); err == nil && v > 0 {
		offset = v
	}
	// Parsed as int, the type the page budget takes, so nothing is narrowed.
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v > 0 {
		limit = min(v, 100)
	}
	positions, total, err := s.duckDB.CheckFailureRows(r.Context(), ds.SnapshotPath, *run.CheckFailure, offset, int64(limit))
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "cannot read the retained check snapshot")
		return
	}
	body := map[string]any{"positions": positions, "total": total, "offset": offset, "limit": limit, "datasetId": ds.ID}
	// Cell values are sent only when asked for, to show them on screen.
	if r.URL.Query().Get("rows") == "true" {
		if err := checkPageShape(ds, limit); err != nil {
			s.writeErr(w, err)
			return
		}
		rows, err := s.duckDB.SnapshotRows(r.Context(), ds.SnapshotPath, ds.Columns, positions, maxPageBytes)
		if err != nil {
			s.writeErr(w, err)
			return
		}
		body["rows"], body["columns"] = rows, ds.Columns
	}
	writeJSON(w, http.StatusOK, body)
}
