package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"refinery/src/backend/domain"
)

func TestHandleUpdateRowUpdatesCellAndColumnMetadata(t *testing.T) {
	s := &Server{
		mux: http.NewServeMux(),
		datasets: map[string]*domain.Dataset{
			"ds-1": {
				ID:   "ds-1",
				Name: "sample",
				Columns: []domain.Column{
					{Name: "name", Type: domain.ColumnTypeString, UniqueCount: 2},
					{Name: "score", Type: domain.ColumnTypeInteger, UniqueCount: 2},
				},
				Rows: []domain.Row{
					{"name": "Ada", "score": 1},
					{"name": "Grace", "score": 2},
				},
				RowCount:  2,
				CreatedAt: time.Now(),
			},
		},
	}
	s.registerRoutes()

	body := bytes.NewBufferString(`{"column":"score","value":""}`)
	req := httptest.NewRequest(http.MethodPut, "/datasets/ds-1/rows/1", body)
	rec := httptest.NewRecorder()

	s.mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	var res struct {
		Dataset domain.Dataset `json:"dataset"`
		Row     domain.Row     `json:"row"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&res); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got := res.Row["score"]; got != nil {
		t.Fatalf("updated row score = %#v, want nil", got)
	}

	ds := s.datasets["ds-1"]
	if got := ds.Rows[1]["score"]; got != nil {
		t.Fatalf("cached score = %#v, want nil", got)
	}
	if got := ds.Columns[1].NullCount; got != 1 {
		t.Fatalf("score null count = %d, want 1", got)
	}
	if got := ds.Columns[1].UniqueCount; got != 1 {
		t.Fatalf("score unique count = %d, want 1", got)
	}
	if len(res.Dataset.Rows) != 0 {
		t.Fatalf("response dataset included %d rows, want metadata only", len(res.Dataset.Rows))
	}
}

func TestReadBodySizeLimit(t *testing.T) {
	s := &Server{
		mux:      http.NewServeMux(),
		datasets: make(map[string]*domain.Dataset),
	}
	s.registerRoutes()

	// Build a body larger than the 4 MiB limit.
	oversized := bytes.Repeat([]byte("x"), int(maxRequestBodyBytes)+1)
	req := httptest.NewRequest(http.MethodPost, "/workflows", bytes.NewReader(oversized))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	s.mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for oversized body, got %d (body: %s)", rec.Code, rec.Body.String())
	}
}
