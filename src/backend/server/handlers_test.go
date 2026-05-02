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

func TestCORSMiddleware(t *testing.T) {
	handler := corsMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Trusted origin (Tauri production) gets CORS header
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Origin", "tauri://localhost")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "tauri://localhost" {
		t.Errorf("expected tauri://localhost, got %q", got)
	}

	// Untrusted origin gets no CORS header
	req2 := httptest.NewRequest("GET", "/", nil)
	req2.Header.Set("Origin", "https://evil.example.com")
	w2 := httptest.NewRecorder()
	handler.ServeHTTP(w2, req2)
	if got := w2.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("expected no ACAO header for untrusted origin, got %q", got)
	}

	// Untrusted preflight gets 403
	req3 := httptest.NewRequest("OPTIONS", "/", nil)
	req3.Header.Set("Origin", "https://evil.example.com")
	w3 := httptest.NewRecorder()
	handler.ServeHTTP(w3, req3)
	if w3.Code != http.StatusForbidden {
		t.Errorf("expected 403 for untrusted preflight, got %d", w3.Code)
	}

	// Localhost dev server is trusted
	req4 := httptest.NewRequest("GET", "/", nil)
	req4.Header.Set("Origin", "http://localhost:5173")
	w4 := httptest.NewRecorder()
	handler.ServeHTTP(w4, req4)
	if got := w4.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Errorf("expected http://localhost:5173, got %q", got)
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
