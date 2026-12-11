// Package events implements a WebSocket-based event hub for streaming
// real-time execution updates from the Go backend to the React frontend.
//
// Event types (per technical spec §10):
//   - node.state.changed
//   - run.started
//   - run.progress
//   - run.log.appended
//   - run.failed
//   - run.completed
//   - artifact.created
//   - workflow.stale
//   - binding.needs_review
//   - profile.updated
//   - chart.updated
package events

import (
	"encoding/json"
	"log"
	"net/http"
	"sync"

	"github.com/gorilla/websocket"
)

// Event is the envelope sent to all connected clients.
type Event struct {
	Type    string `json:"type"`
	Payload any    `json:"payload"`
}

// RunProgressPayload is the payload for run.progress events.
type RunProgressPayload struct {
	RunID         string `json:"runId"`
	NodeID        string `json:"nodeId,omitempty"`
	Phase         string `json:"phase,omitempty"`
	RowsProcessed int64  `json:"rowsProcessed,omitempty"`
	TotalRows     int64  `json:"totalRows,omitempty"`
	Message       string `json:"message,omitempty"`
}

// RunLogPayload is the payload for run.log.appended events.
type RunLogPayload struct {
	RunID   string `json:"runId"`
	Level   string `json:"level"`
	Message string `json:"message"`
}

// NodeStatePayload is the payload for node.state.changed events.
type NodeStatePayload struct {
	NodeID     string `json:"nodeId"`
	WorkflowID string `json:"workflowId"`
	State      string `json:"state"`
}

// Hub manages WebSocket connections and broadcasts events.
type Hub struct {
	mu       sync.RWMutex
	clients  map[*client]struct{}
	upgrader websocket.Upgrader
}

// client represents a single WebSocket connection.
type client struct {
	conn *websocket.Conn
	send chan []byte
}

// Protocol is the WebSocket subprotocol the event stream negotiates. Clients
// offer it alongside their authentication subprotocol; browsers require the
// server to select one of the offered protocols.
const Protocol = "refinery.events"

// New creates a new Hub ready to accept connections.
func New() *Hub {
	return &Hub{
		clients: make(map[*client]struct{}),
		upgrader: websocket.Upgrader{
			Subprotocols: []string{Protocol},
			CheckOrigin: func(r *http.Request) bool {
				return isTrustedOrigin(r.Header.Get("Origin"))
			},
		},
	}
}

// trustedOrigins are the Tauri webview origins (macOS/Linux, Windows) and the
// Vite dev server from tauri.conf.json devUrl. Other local ports are not
// trusted: any local web page could otherwise open the stream.
var trustedOrigins = map[string]bool{
	"tauri://localhost":       true,
	"http://tauri.localhost":  true,
	"https://tauri.localhost": true,
	"http://localhost:5173":   true,
	"http://127.0.0.1:5173":   true,
}

func isTrustedOrigin(origin string) bool {
	return trustedOrigins[origin]
}

// ServeHTTP upgrades an HTTP connection to WebSocket and registers the client.
func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("events: upgrade: %v", err)
		return
	}
	c := &client{conn: conn, send: make(chan []byte, 256)}
	h.register(c)
	go c.writePump()
	c.readPump(func() { h.unregister(c) })
}

// Publish broadcasts an event to all connected clients.
// Non-blocking — drops undeliverable messages to a slow client.
func (h *Hub) Publish(eventType string, payload any) {
	ev := Event{Type: eventType, Payload: payload}
	data, err := json.Marshal(ev)
	if err != nil {
		log.Printf("events: marshal %q: %v", eventType, err)
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.clients {
		select {
		case c.send <- data:
		default:
			// Client buffer full — drop this message
		}
	}
}

func (h *Hub) register(c *client) {
	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()
}

func (h *Hub) unregister(c *client) {
	h.mu.Lock()
	if _, ok := h.clients[c]; ok {
		delete(h.clients, c)
		close(c.send)
	}
	h.mu.Unlock()
}

// writePump pumps messages from the send channel to the WebSocket.
func (c *client) writePump() {
	defer c.conn.Close()
	for msg := range c.send {
		if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
			return
		}
	}
}

// readPump reads (and discards) messages from the client, detects close frames.
func (c *client) readPump(onClose func()) {
	defer func() {
		onClose()
		c.conn.Close()
	}()
	c.conn.SetReadLimit(512)
	for {
		if _, _, err := c.conn.ReadMessage(); err != nil {
			return
		}
	}
}
