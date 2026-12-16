package server

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"datamancer/src/backend/events"

	"github.com/gorilla/websocket"
)

const testToken = "0123456789abcdef"

func authTestHandler(port int) http.Handler {
	return withLocalAuth(testToken, port, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
}

func TestLocalAuthRequiresHostAndToken(t *testing.T) {
	handler := authTestHandler(4242)
	tests := []struct {
		name   string
		host   string
		auth   string
		method string
		want   int
	}{
		{name: "valid bearer", host: "127.0.0.1:4242", auth: "Bearer " + testToken, want: http.StatusOK},
		{name: "localhost host", host: "localhost:4242", auth: "Bearer " + testToken, want: http.StatusOK},
		{name: "missing token", host: "127.0.0.1:4242", want: http.StatusUnauthorized},
		{name: "wrong token", host: "127.0.0.1:4242", auth: "Bearer nope", want: http.StatusUnauthorized},
		{name: "token prefix only", host: "127.0.0.1:4242", auth: "Bearer " + testToken[:8], want: http.StatusUnauthorized},
		{name: "non-bearer scheme", host: "127.0.0.1:4242", auth: "Basic " + testToken, want: http.StatusUnauthorized},
		{name: "rebinding host", host: "evil.example.com:4242", auth: "Bearer " + testToken, want: http.StatusForbidden},
		{name: "other port", host: "127.0.0.1:9999", auth: "Bearer " + testToken, want: http.StatusForbidden},
		{name: "unauthenticated preflight", host: "127.0.0.1:4242", method: http.MethodOptions, want: http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			method := tt.method
			if method == "" {
				method = http.MethodGet
			}
			req := httptest.NewRequest(method, "/datasets", nil)
			req.Host = tt.host
			if tt.auth != "" {
				req.Header.Set("Authorization", tt.auth)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d", rec.Code, tt.want)
			}
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
				t.Fatalf("unexpected CORS header %q", got)
			}
			if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
				t.Fatalf("X-Content-Type-Options = %q, want nosniff (also on rejections)", got)
			}
		})
	}
}

func TestLocalAuthTokenSubprotocolOnlyForWebSocketUpgrades(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/datasets", nil)
	req.Host = "127.0.0.1:4242"
	req.Header.Set("Sec-WebSocket-Protocol", tokenSubprotocolPrefix+testToken)
	rec := httptest.NewRecorder()
	authTestHandler(4242).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("plain request with token subprotocol: status = %d, want 401", rec.Code)
	}
}

func TestEventStreamAuthenticatesWithSubprotocol(t *testing.T) {
	// httptest picks the port, so wire the middleware after listening.
	var handler http.Handler
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { handler.ServeHTTP(w, r) }))
	defer srv.Close()
	port := srv.Listener.Addr().(*net.TCPAddr).Port
	handler = withLocalAuth(testToken, port, events.New())
	wsURL := "ws://" + strings.TrimPrefix(srv.URL, "http://") + "/events"
	header := http.Header{"Origin": {"tauri://localhost"}}

	dialer := websocket.Dialer{Subprotocols: []string{events.Protocol, tokenSubprotocolPrefix + testToken}}
	conn, resp, err := dialer.Dial(wsURL, header)
	if err != nil {
		t.Fatalf("authenticated dial: %v", err)
	}
	if got := resp.Header.Get("Sec-WebSocket-Protocol"); got != events.Protocol {
		t.Fatalf("negotiated protocol = %q, want %q (token must never be echoed)", got, events.Protocol)
	}
	conn.Close() //nolint:errcheck

	bad := websocket.Dialer{Subprotocols: []string{events.Protocol, tokenSubprotocolPrefix + "wrong"}}
	if conn, resp, err := bad.Dial(wsURL, header); err == nil {
		conn.Close() //nolint:errcheck
		t.Fatal("dial with wrong token succeeded")
	} else if resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong token: resp = %v, want 401", resp)
	}
}
