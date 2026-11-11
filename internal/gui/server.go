package gui

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"playp2p/internal/logger"
	"playp2p/internal/p2p"
)

//go:embed web/*
var webFS embed.FS

type Server struct {
	httpServer *http.Server
	listener   net.Listener
	hostPeer   *p2p.HostPeer
	clientPeer *p2p.ClientPeer
	log        *logger.Logger
	upgrader   websocket.Upgrader
	wsClients  map[*websocket.Conn]bool
	wsMu       sync.Mutex
	actualURL  string
}

func NewServer(l *logger.Logger) *Server {
	if l == nil {
		l = logger.DefaultLogger
	}
	return &Server{
		log:       l,
		wsClients: make(map[*websocket.Conn]bool),
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
	}
}

func (s *Server) Start(port int) (string, error) {
	listenAddr := fmt.Sprintf("127.0.0.1:%d", port)
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return "", fmt.Errorf("bind GUI server: %w", err)
	}
	s.listener = ln
	s.actualURL = fmt.Sprintf("http://%s", ln.Addr().String())

	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/ws", s.handleWS)
	mux.HandleFunc("/api/stats", s.handleStats)
	mux.HandleFunc("/api/host/init", s.handleHostInit)
	mux.HandleFunc("/api/host/answer", s.handleHostAnswer)
	mux.HandleFunc("/api/join/init", s.handleJoinInit)

	s.httpServer = &http.Server{Handler: mux}

	// Forward logger entries over WebSocket
	s.log.Subscribe(func(entry logger.LogEntry) {
		s.broadcastWS("log", entry)
	})

	// Periodic stats tick broadcast
	go func() {
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			var snap p2p.StatsSnapshot
			if s.hostPeer != nil {
				s.hostPeer.Stats().Tick()
				snap = s.hostPeer.Stats().Snapshot()
			} else if s.clientPeer != nil {
				s.clientPeer.Stats().Tick()
				snap = s.clientPeer.Stats().Snapshot()
			}
			s.broadcastWS("stats", snap)
		}
	}()

	go func() {
		_ = s.httpServer.Serve(ln)
	}()

	s.log.Info("GUI Desktop Web Server active on %s", s.actualURL)
	return s.actualURL, nil
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	content, err := webFS.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, "Asset not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(content)
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	s.wsMu.Lock()
	s.wsClients[conn] = true
	s.wsMu.Unlock()

	// Pre-fill existing logs
	for _, entry := range s.log.Entries() {
		_ = conn.WriteJSON(map[string]any{"type": "log", "data": entry})
	}

	go func() {
		defer func() {
			s.wsMu.Lock()
			delete(s.wsClients, conn)
			s.wsMu.Unlock()
			_ = conn.Close()
		}()
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()
}

func (s *Server) broadcastWS(msgType string, data any) {
	payload := map[string]any{"type": msgType, "data": data}
	s.wsMu.Lock()
	defer s.wsMu.Unlock()
	for c := range s.wsClients {
		_ = c.WriteJSON(payload)
	}
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	var snap p2p.StatsSnapshot
	if s.hostPeer != nil {
		snap = s.hostPeer.Stats().Snapshot()
	} else if s.clientPeer != nil {
		snap = s.clientPeer.Stats().Snapshot()
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(snap)
}

func (s *Server) handleHostInit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Port int `json:"port"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Port <= 0 {
		req.Port = 25565
	}

	if s.hostPeer != nil {
		_ = s.hostPeer.Close()
	}
	if s.clientPeer != nil {
		_ = s.clientPeer.Close()
	}

	hp := p2p.NewHostPeer(p2p.HostConfig{
		GamePort: req.Port,
		Logger:   s.log,
	})
	s.hostPeer = hp

	token, err := hp.Init(context.Background())
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"error": err.Error()})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"token": token})
}

func (s *Server) handleHostAnswer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Token == "" {
		http.Error(w, "missing token", http.StatusBadRequest)
		return
	}

	if s.hostPeer == nil {
		http.Error(w, "host peer not initialized", http.StatusBadRequest)
		return
	}

	if err := s.hostPeer.ConnectRemoteAnswer(req.Token); err != nil {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"error": err.Error()})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"success": true})
}

func (s *Server) handleJoinInit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Port  int    `json:"port"`
		Token string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Token == "" {
		http.Error(w, "missing token or port", http.StatusBadRequest)
		return
	}
	if req.Port <= 0 {
		req.Port = 25565
	}

	if s.hostPeer != nil {
		_ = s.hostPeer.Close()
	}
	if s.clientPeer != nil {
		_ = s.clientPeer.Close()
	}

	cp := p2p.NewClientPeer(p2p.ClientConfig{
		LocalPort:  req.Port,
		OfferToken: req.Token,
		Logger:     s.log,
	})
	s.clientPeer = cp

	answerToken, err := cp.Init(context.Background())
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"error": err.Error()})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"token": answerToken})
}

func (s *Server) Stop() {
	if s.hostPeer != nil {
		_ = s.hostPeer.Close()
	}
	if s.clientPeer != nil {
		_ = s.clientPeer.Close()
	}
	if s.httpServer != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = s.httpServer.Shutdown(ctx)
	}
}
