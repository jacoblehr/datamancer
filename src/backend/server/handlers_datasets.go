package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"refinery/src/backend/domain"
	"refinery/src/backend/duckdb"
	"refinery/src/backend/store"
)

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
	if !s.snapshotWork.TryLock() {
		s.datasetError(w, errSnapshotBusy)
		return
	}
	defer s.snapshotWork.Unlock()
	id := r.PathValue("id")
	meta, err := s.store.GetDataset(id)
	if errors.Is(err, store.ErrDatasetNotFound) {
		s.removeDataset(id)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	// Metadata, cached view and snapshot file all go.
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
	meta, err := s.bindingDataset(r.Context(), r.PathValue("id"))
	if err != nil {
		s.datasetError(w, err)
		return
	}
	if meta.SnapshotPath == "" || s.duckDB == nil {
		writeError(w, http.StatusConflict, "this dataset has no snapshot to search")
		return
	}
	if err := materializationShape(meta, q.Limit); err != nil {
		s.datasetError(w, err)
		return
	}
	page, err := s.duckDB.QueryGridPage(r.Context(), meta.SnapshotPath, meta.Columns, q, maxGoValueBytes)
	if err != nil {
		s.queryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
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
