package server

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"

	"github.com/gorilla/websocket"
)

// Local IPC authentication.
//
// Start generates a per-launch secret and hands it to the Tauri shell on
// stdout, a pipe only the parent process reads. Every request must present
// it: the Rust proxy sends `Authorization: Bearer <token>`. Browsers cannot set
// headers on WebSocket handshakes, so the event stream offers it as the
// subprotocol `datamancer.token.<token>` alongside events.Protocol.
//
// Without this, any local process, or any web page via DNS rebinding or
// simple cross-site requests, could drive the backend on its loopback port.

const (
	authTokenBytes         = 32
	tokenSubprotocolPrefix = "datamancer.token."
)

func newAuthToken() (string, error) {
	b := make([]byte, authTokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("server: generate auth token: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// withLocalAuth rejects requests whose Host is not this loopback listener
// (DNS-rebinding defence) or that lack the launch token.
func withLocalAuth(token string, port int, next http.Handler) http.Handler {
	if token == "" {
		panic("server: withLocalAuth requires a token")
	}
	allowedHosts := map[string]bool{
		fmt.Sprintf("127.0.0.1:%d", port): true,
		fmt.Sprintf("localhost:%d", port): true,
	}
	want := []byte(token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Responses are data (JSON, YAML, CSV): never let a client sniff them as HTML.
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if !allowedHosts[r.Host] {
			writeError(w, http.StatusForbidden, "forbidden host")
			return
		}
		if subtle.ConstantTimeCompare([]byte(requestToken(r)), want) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requestToken extracts the presented token: a Bearer header, or (WebSocket
// upgrades only) the token subprotocol.
func requestToken(r *http.Request) string {
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		return strings.TrimPrefix(h, "Bearer ")
	}
	if websocket.IsWebSocketUpgrade(r) {
		for _, p := range websocket.Subprotocols(r) {
			if strings.HasPrefix(p, tokenSubprotocolPrefix) {
				return strings.TrimPrefix(p, tokenSubprotocolPrefix)
			}
		}
	}
	return ""
}
