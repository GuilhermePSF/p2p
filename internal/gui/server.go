package gui

import (
	"context"
	"embed"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"playp2p/internal/dht"
	"playp2p/internal/logger"
	"playp2p/internal/p2p"
)

//go:embed web/*
var webFS embed.FS

// Server hosts the local web-based Desktop GUI and WebRTC peer orchestrator.
type Server struct {
	httpServer  *http.Server
	listener    net.Listener
	hub         *WSHub
	hostPeer    *p2p.HostPeer
	clientPeer  *p2p.ClientPeer
	dhtSignaler *dht.RoomSignaler
	log         *logger.Logger
	mu          sync.RWMutex
	actualURL   string
}

// NewServer initializes the GUI server.
func NewServer(l *logger.Logger) *Server {
	if l == nil {
		l = logger.DefaultLogger
	}
	return &Server{
		log: l,
		hub: NewWSHub(l),
	}
}

// Handler returns the HTTP handler with all GUI and API routes mounted.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/ws", s.handleWS)
	mux.HandleFunc("/api/stats", s.handleStats)
	mux.HandleFunc("/api/host/init", s.handleHostInit)
	mux.HandleFunc("/api/host/answer", s.handleHostAnswer)
	mux.HandleFunc("/api/join/init", s.handleJoinInit)
	mux.HandleFunc("/api/dht/host", s.handleDHTHost)
	mux.HandleFunc("/api/dht/join", s.handleDHTJoin)
	return mux
}

// HostPeer returns the currently active HostPeer, if any.
func (s *Server) HostPeer() *p2p.HostPeer {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.hostPeer
}

// ClientPeer returns the currently active ClientPeer, if any.
func (s *Server) ClientPeer() *p2p.ClientPeer {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.clientPeer
}

// Start binds the listener, registers routes, and starts telemetry broadcast.
func (s *Server) Start(port int) (string, error) {
	listenAddr := fmt.Sprintf("127.0.0.1:%d", port)
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return "", fmt.Errorf("bind GUI server on %s: %w", listenAddr, err)
	}
	s.listener = ln
	s.actualURL = fmt.Sprintf("http://%s", ln.Addr().String())

	s.httpServer = &http.Server{Handler: s.Handler()}

	// Forward system logs to GUI clients
	s.log.Subscribe(func(entry logger.LogEntry) {
		s.hub.Broadcast("log", entry)
	})

	// Start live telemetry ticker
	go s.startTelemetryTicker()

	go func() {
		_ = s.httpServer.Serve(ln)
	}()

	s.log.Info("GUI Desktop Web Server active on %s", s.actualURL)
	return s.actualURL, nil
}

func (s *Server) startTelemetryTicker() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		s.mu.RLock()
		var snap p2p.StatsSnapshot
		if s.hostPeer != nil {
			s.hostPeer.Stats().Tick()
		}
		if s.clientPeer != nil {
			s.clientPeer.Stats().Tick()
		}

		if s.clientPeer != nil && s.clientPeer.Stats().Snapshot().Status == "connected" {
			snap = s.clientPeer.Stats().Snapshot()
		} else if s.hostPeer != nil {
			snap = s.hostPeer.Stats().Snapshot()
		} else if s.clientPeer != nil {
			snap = s.clientPeer.Stats().Snapshot()
		}
		s.mu.RUnlock()

		s.hub.Broadcast("stats", snap)
	}
}

func (s *Server) cleanupHostLocked() {
	if s.hostPeer != nil {
		_ = s.hostPeer.Close()
		s.hostPeer = nil
	}
}

func (s *Server) cleanupClientLocked() {
	if s.clientPeer != nil {
		_ = s.clientPeer.Close()
		s.clientPeer = nil
	}
}

func (s *Server) getDHTSignalerLocked() (*dht.RoomSignaler, error) {
	if s.dhtSignaler != nil {
		return s.dhtSignaler, nil
	}
	signaler, err := dht.NewRoomSignaler(s.log)
	if err != nil {
		return nil, err
	}
	s.dhtSignaler = signaler
	return signaler, nil
}

// Stop gracefully shuts down active peers and the HTTP server.
func (s *Server) Stop() {
	s.mu.Lock()
	s.cleanupHostLocked()
	s.cleanupClientLocked()
	if s.dhtSignaler != nil {
		_ = s.dhtSignaler.Close()
		s.dhtSignaler = nil
	}
	s.mu.Unlock()

	if s.httpServer != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = s.httpServer.Shutdown(ctx)
	}
}
