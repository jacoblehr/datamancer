package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/duckdb"
	"datamancer/src/backend/store"
)

// ── Datasets ──────────────────────────────────────────────────────────────────

func (s *Server) handleGetDataset(w http.ResponseWriter, r *http.Request) {
	ds, err := s.dataset(r.PathValue("id"))
	if err != nil {
		s.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ds)
}

func (s *Server) handleDeleteDataset(w http.ResponseWriter, r *http.Request) {
	if !s.snapshotWork.TryLock() {
		s.writeErr(w, errSnapshotBusy)
		return
	}
	defer s.snapshotWork.Unlock()
	id := r.PathValue("id")
	meta, err := s.store.GetDataset(id)
	if errors.Is(err, store.ErrDatasetNotFound) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	// Metadata, cache entry and snapshot file all go.
	if _, err := s.deleteDataset(meta); err != nil {
		s.internalError(w, err)
		return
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
		s.writeErr(w, err)
		return
	}

	writeJSON(w, http.StatusOK, rowsResponse{
		Rows:   rows,
		Total:  total,
		Offset: offset,
		Limit:  limit,
	})
}

// handleQueryRows searches, filters and sorts a whole snapshot and returns
// one page with each row's position in the snapshot.
func (s *Server) handleQueryRows(w http.ResponseWriter, r *http.Request) {
	var q duckdb.GridQuery
	if err := readBody(w, r, &q); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	q.Offset = max(q.Offset, 0)
	if q.Limit <= 0 || q.Limit > 1000 {
		q.Limit = 100
	}
	meta, err := s.dataset(r.PathValue("id"))
	if err != nil {
		s.writeErr(w, err)
		return
	}
	if meta.SnapshotPath == "" {
		writeError(w, http.StatusConflict, "this dataset has no snapshot to search")
		return
	}
	if err := checkPageShape(meta, q.Limit); err != nil {
		s.writeErr(w, err)
		return
	}
	page, err := s.duckDB.QueryGridPage(r.Context(), meta.SnapshotPath, meta.Columns, q, maxPageBytes)
	if err != nil {
		s.writeInputErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

// ── Profile ───────────────────────────────────────────────────────────────────

// affectedRowsPageMax bounds one affected-rows page, matching the grid's page size.
const affectedRowsPageMax = 100

// handleAffectedRows returns one page of the snapshot rows that a profile
// observation flags. It is read-only and never changes the dataset or a workflow.
func (s *Server) handleAffectedRows(w http.ResponseWriter, r *http.Request) {
	var q duckdb.AffectedRowsQuery
	if err := readBody(w, r, &q); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if q.Kind != duckdb.AffectedKindWhitespace && q.Kind != duckdb.AffectedKindDuplicateRows && q.Kind != duckdb.AffectedKindNull {
		writeError(w, http.StatusBadRequest, "kind must be leading_trailing_whitespace, high_null_rate or duplicate_rows")
		return
	}
	if q.Kind != duckdb.AffectedKindDuplicateRows && q.Column == "" {
		writeError(w, http.StatusBadRequest, "this kind of rows needs a column")
		return
	}
	if q.Offset < 0 || q.Limit < 0 {
		writeError(w, http.StatusBadRequest, "offset and limit must not be negative")
		return
	}
	if q.Limit == 0 || q.Limit > affectedRowsPageMax {
		q.Limit = affectedRowsPageMax
	}
	meta, err := s.dataset(r.PathValue("id"))
	if err != nil {
		s.writeErr(w, err)
		return
	}
	if meta.SnapshotPath == "" {
		writeError(w, http.StatusConflict, "this dataset has no snapshot to search")
		return
	}
	if err := checkPageShape(meta, q.Limit); err != nil {
		s.writeErr(w, err)
		return
	}
	page, err := s.duckDB.QueryAffectedPage(r.Context(), meta.SnapshotPath, meta.Columns, q, maxPageBytes)
	if err != nil {
		s.writeInputErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) handleProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, err := s.profileDataset(r.Context(), id)
	if err != nil {
		s.writeErr(w, err)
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
		s.writeErr(w, err)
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

// getDatasetPage reads one page straight from the dataset's immutable
// snapshot, so evicting a shared view cannot invalidate an in-flight read.
// The shape and byte budgets refuse oversized pages before rows reach Go.
func (s *Server) getDatasetPage(ctx context.Context, id string, offset, limit int) ([]domain.Row, int64, error) {
	meta, err := s.dataset(id)
	if err != nil {
		return nil, 0, err
	}
	if err := checkPageShape(meta, limit); err != nil {
		return nil, 0, err
	}
	size, err := s.duckDB.SnapshotPageValueBytes(ctx, meta.SnapshotPath, meta.Columns, offset, limit)
	if err != nil {
		return nil, 0, err
	}
	if size > maxPageBytes {
		return nil, 0, fmt.Errorf("%w: page exceeds 16 MiB; request fewer rows", errResultTooLarge)
	}
	rows, err := s.duckDB.PageSnapshotRows(ctx, meta.SnapshotPath, offset, limit)
	if err != nil {
		return nil, 0, err
	}
	if err := checkPageBytes(rows); err != nil {
		return nil, 0, err
	}
	return rows, meta.RowCount, nil
}
