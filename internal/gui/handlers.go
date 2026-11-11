package gui

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/gorilla/websocket"
	"playp2p/internal/p2p"
)

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	content, err := webFS.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, "GUI asset not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(content)
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	s.hub.Register(conn)

	go func() {
		defer s.hub.Unregister(conn)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	var snap p2p.StatsSnapshot
	if s.hostPeer != nil {
		snap = s.hostPeer.Stats().Snapshot()
	} else if s.clientPeer != nil {
		snap = s.clientPeer.Stats().Snapshot()
	}
	s.mu.RUnlock()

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

	s.mu.Lock()
	s.cleanupPeersLocked()

	hp := p2p.NewHostPeer(p2p.HostConfig{
		GamePort: req.Port,
		Logger:   s.log,
	})
	s.hostPeer = hp
	s.mu.Unlock()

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
		http.Error(w, "missing token parameter", http.StatusBadRequest)
		return
	}

	s.mu.RLock()
	hp := s.hostPeer
	s.mu.RUnlock()

	if hp == nil {
		http.Error(w, "host peer not initialized", http.StatusBadRequest)
		return
	}

	if err := hp.ConnectRemoteAnswer(req.Token); err != nil {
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
		http.Error(w, "missing token or port parameter", http.StatusBadRequest)
		return
	}
	if req.Port <= 0 {
		req.Port = 25565
	}

	s.mu.Lock()
	s.cleanupPeersLocked()

	cp := p2p.NewClientPeer(p2p.ClientConfig{
		LocalPort:  req.Port,
		OfferToken: req.Token,
		Logger:     s.log,
	})
	s.clientPeer = cp
	s.mu.Unlock()

	answerToken, err := cp.Init(context.Background())
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"error": err.Error()})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"token": answerToken})
}
