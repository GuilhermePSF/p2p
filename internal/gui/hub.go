package gui

import (
	"net/http"
	"sync"

	"github.com/gorilla/websocket"
	"playp2p/internal/logger"
)

// WSHub manages active WebSocket clients for real-time dashboard telemetry and log streaming.
type WSHub struct {
	clients      map[*websocket.Conn]bool
	mu           sync.Mutex
	upgrader     websocket.Upgrader
	log          *logger.Logger
	onConnect    func()
	onDisconnect func(remainingCount int)
}

// NewWSHub creates a new WSHub.
func NewWSHub(l *logger.Logger) *WSHub {
	return &WSHub{
		clients: make(map[*websocket.Conn]bool),
		log:     l,
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
	}
}

// SetCallbacks registers lifecycle callbacks for client connections and disconnections.
func (h *WSHub) SetCallbacks(onConnect func(), onDisconnect func(int)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.onConnect = onConnect
	h.onDisconnect = onDisconnect
}

// ClientCount returns the number of active WebSocket connections.
func (h *WSHub) ClientCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.clients)
}

// Register adds a new client and streams past log history.
func (h *WSHub) Register(conn *websocket.Conn) {
	h.mu.Lock()
	h.clients[conn] = true
	cb := h.onConnect
	h.mu.Unlock()

	if cb != nil {
		cb()
	}

	// Pre-fill existing logs to the newly connected GUI client
	for _, entry := range h.log.Entries() {
		_ = conn.WriteJSON(map[string]any{"type": "log", "data": entry})
	}
}

// Unregister closes and removes a client connection.
func (h *WSHub) Unregister(conn *websocket.Conn) {
	h.mu.Lock()
	delete(h.clients, conn)
	rem := len(h.clients)
	cb := h.onDisconnect
	h.mu.Unlock()

	_ = conn.Close()

	if cb != nil {
		cb(rem)
	}
}

// Broadcast sends a JSON message payload to all active GUI clients.
func (h *WSHub) Broadcast(msgType string, data any) {
	payload := map[string]any{"type": msgType, "data": data}
	h.mu.Lock()
	defer h.mu.Unlock()
	for client := range h.clients {
		_ = client.WriteJSON(payload)
	}
}
