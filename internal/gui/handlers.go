package gui

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"playp2p/internal/dht"
	"playp2p/internal/p2p"
)

func writeJSON(w http.ResponseWriter, statusCode int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(data)
}

func writeJSONError(w http.ResponseWriter, message string, statusCode int) {
	writeJSON(w, statusCode, map[string]any{"error": message})
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	content, err := webFS.ReadFile("web/index.html")
	if err != nil {
		writeJSONError(w, "GUI asset not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(content)
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := s.hub.upgrader.Upgrade(w, r, nil)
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
	if s.clientPeer != nil && s.clientPeer.Stats().Snapshot().Status == "connected" {
		snap = s.clientPeer.Stats().Snapshot()
	} else if s.hostPeer != nil {
		snap = s.hostPeer.Stats().Snapshot()
	} else if s.clientPeer != nil {
		snap = s.clientPeer.Stats().Snapshot()
	}
	s.mu.RUnlock()

	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleHostInit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Port int `json:"port"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Port <= 0 || req.Port > 65535 {
		req.Port = 25565
	}

	s.mu.Lock()
	s.cleanupHostLocked()

	hp := p2p.NewHostPeer(p2p.HostConfig{
		GamePort: req.Port,
		Logger:   s.log,
	})
	s.hostPeer = hp
	s.mu.Unlock()

	token, err := hp.Init(context.Background())
	if err != nil {
		writeJSONError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"token": token})
}

func (s *Server) handleHostAnswer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Token) == "" {
		writeJSONError(w, "Answer token parameter is required", http.StatusBadRequest)
		return
	}

	s.mu.RLock()
	hp := s.hostPeer
	s.mu.RUnlock()

	if hp == nil {
		writeJSONError(w, "Host session is not active. Please click 'GENERATE INVITE TOKEN' first.", http.StatusBadRequest)
		return
	}

	if err := hp.ConnectRemoteAnswer(req.Token); err != nil {
		writeJSONError(w, err.Error(), http.StatusBadRequest)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

func (s *Server) handleJoinInit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Port  int    `json:"port"`
		Token string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Token) == "" {
		writeJSONError(w, "Host invite token is required", http.StatusBadRequest)
		return
	}
	if req.Port <= 0 || req.Port > 65535 {
		req.Port = 25565
	}

	s.mu.Lock()
	s.cleanupClientLocked()

	cp := p2p.NewClientPeer(p2p.ClientConfig{
		LocalPort:  req.Port,
		OfferToken: req.Token,
		Logger:     s.log,
	})
	s.clientPeer = cp
	s.mu.Unlock()

	answerToken, err := cp.Init(context.Background())
	if err != nil {
		writeJSONError(w, err.Error(), http.StatusBadRequest)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"token": answerToken,
		"port":  cp.BoundPort(),
	})
}

func isValidRoomCode(room string) bool {
	if len(room) == 0 || len(room) > 32 {
		return false
	}
	for _, c := range room {
		if !((c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func (s *Server) handleDHTHost(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Port int    `json:"port"`
		Room string `json:"room"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		req.Port = 25565
	}
	if req.Port <= 0 || req.Port > 65535 {
		req.Port = 25565
	}
	room := strings.ToUpper(strings.TrimSpace(req.Room))
	if room != "" {
		if !isValidRoomCode(room) {
			writeJSONError(w, "Invalid room code format (must be alphanumeric, hyphens, or underscores)", http.StatusBadRequest)
			return
		}
	} else {
		room = dht.GenerateRandomRoomCode()
	}

	s.mu.Lock()
	s.cleanupHostLocked()
	hp := p2p.NewHostPeer(p2p.HostConfig{
		GamePort: req.Port,
		Logger:   s.log,
	})
	s.hostPeer = hp

	signaler, err := s.getDHTSignalerLocked()
	if err != nil {
		s.mu.Unlock()
		writeJSONError(w, fmt.Sprintf("Failed to initialize BitTorrent DHT: %v", err), http.StatusInternalServerError)
		return
	}
	s.mu.Unlock()

	token, err := hp.Init(context.Background())
	if err != nil {
		writeJSONError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if err := signaler.PublishOffer(context.Background(), room, token); err != nil {
		writeJSONError(w, fmt.Sprintf("Failed to publish offer to DHT: %v", err), http.StatusInternalServerError)
		return
	}

	// Wait for player answer in background
	go func(targetRoom string, peer *p2p.HostPeer) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		ans, err := signaler.WaitForAnswer(ctx, targetRoom)
		if err != nil {
			s.log.Warn("DHT wait for answer: %v", err)
			return
		}
		if err := peer.ConnectRemoteAnswer(ans); err != nil {
			s.log.Error("Failed to apply answer from DHT: %v", err)
		}
	}(room, hp)

	writeJSON(w, http.StatusOK, map[string]any{
		"room":    room,
		"token":   token,
		"success": true,
	})
}

func (s *Server) handleDHTJoin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Port int    `json:"port"`
		Room string `json:"room"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Room) == "" {
		writeJSONError(w, "Room code parameter is required", http.StatusBadRequest)
		return
	}
	if req.Port <= 0 || req.Port > 65535 {
		req.Port = 25565
	}
	room := strings.ToUpper(strings.TrimSpace(req.Room))
	if !isValidRoomCode(room) {
		writeJSONError(w, "Invalid room code format (must be alphanumeric, hyphens, or underscores)", http.StatusBadRequest)
		return
	}

	s.mu.Lock()
	s.cleanupClientLocked()
	signaler, err := s.getDHTSignalerLocked()
	if err != nil {
		s.mu.Unlock()
		writeJSONError(w, fmt.Sprintf("Failed to initialize BitTorrent DHT: %v", err), http.StatusInternalServerError)
		return
	}
	s.mu.Unlock()

	// Locate offer on DHT (up to 60 seconds)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	offerToken, err := signaler.GetOffer(ctx, room)
	if err != nil {
		writeJSONError(w, fmt.Sprintf("Room [%s] not found on BitTorrent DHT: %v", room, err), http.StatusNotFound)
		return
	}

	s.mu.Lock()
	cp := p2p.NewClientPeer(p2p.ClientConfig{
		LocalPort:  req.Port,
		OfferToken: offerToken,
		Logger:     s.log,
	})
	s.clientPeer = cp
	s.mu.Unlock()

	ansToken, err := cp.Init(context.Background())
	if err != nil {
		writeJSONError(w, fmt.Sprintf("Failed to init client: %v", err), http.StatusBadRequest)
		return
	}

	if err := signaler.PublishAnswer(context.Background(), room, ansToken); err != nil {
		s.log.Warn("Failed to announce answer to DHT: %v", err)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"room":    room,
		"port":    cp.BoundPort(),
		"success": true,
	})
}

func (s *Server) handleShutdown(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	all := r.URL.Query().Get("all") == "true"

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": "Shutting down PlayP2P...",
		"all":     all,
	})

	s.TriggerShutdown(all)
}
