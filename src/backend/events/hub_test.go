package events

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

func TestHubWebSocketOriginPolicy(t *testing.T) {
	tests := []struct {
		name       string
		origin     string
		wantAccept bool
	}{
		{name: "tauri", origin: "tauri://localhost", wantAccept: true},
		{name: "tauri windows", origin: "http://tauri.localhost", wantAccept: true},
		{name: "localhost dev", origin: "http://localhost:5173", wantAccept: true},
		{name: "other localhost port", origin: "http://localhost:8080", wantAccept: false},
		{name: "evil", origin: "https://evil.example.com", wantAccept: false},
		{name: "missing", origin: "", wantAccept: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(New())
			defer srv.Close()

			header := http.Header{}
			if tt.origin != "" {
				header.Set("Origin", tt.origin)
			}
			wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
			conn, resp, err := websocket.DefaultDialer.Dial(wsURL, header)
			if tt.wantAccept {
				if err != nil {
					t.Fatalf("Dial: %v", err)
				}
				conn.Close() //nolint:errcheck
				return
			}
			if err == nil {
				conn.Close() //nolint:errcheck
				t.Fatal("Dial succeeded for untrusted origin")
			}
			if resp == nil || resp.StatusCode != http.StatusForbidden {
				status := 0
				if resp != nil {
					status = resp.StatusCode
				}
				t.Fatalf("status = %d, want 403", status)
			}
		})
	}
}
