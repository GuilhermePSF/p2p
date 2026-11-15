package gui

import (
	"context"
	"embed"
	"fmt"
	"net"
	"net/http"
	"strings"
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
	httpServer    *http.Server
	listener      net.Listener
	hub           *WSHub
	hostPeer      *p2p.HostPeer
	clientPeer    *p2p.ClientPeer
	dhtSignaler   *dht.RoomSignaler
	log           *logger.Logger
	mu            sync.RWMutex
	actualURL     string
	watchdogTimer *time.Timer
	watchdogMu    sync.Mutex
	hasConnected  bool
	shutdownOnce  sync.Once
	onShutdown    func()
}

// NewServer initializes the GUI server.
func NewServer(l *logger.Logger) *Server {
	if l == nil {
		l = logger.DefaultLogger
	}
	s := &Server{
		log: l,
		hub: NewWSHub(l),
	}

	// Configure WebSocket hub callbacks to manage the inactivity watchdog
	s.hub.SetCallbacks(s.onClientConnect, s.onClientDisconnect)

	return s
}

func (s *Server) onClientConnect() {
	s.watchdogMu.Lock()
	defer s.watchdogMu.Unlock()
	s.hasConnected = true
	if s.watchdogTimer != nil {
		s.watchdogTimer.Stop()
		s.watchdogTimer = nil
		s.log.Info("Browser client connected. Watchdog disarmed.")
	}
}

func (s *Server) onClientDisconnect(remainingCount int) {
	if remainingCount == 0 {
		s.watchdogMu.Lock()
		defer s.watchdogMu.Unlock()
		if s.hasConnected {
			if s.watchdogTimer != nil {
				s.watchdogTimer.Stop()
			}
			s.log.Info("All browser clients disconnected. Watchdog armed (60s)...")
			s.watchdogTimer = time.AfterFunc(60*time.Second, s.onWatchdogTimeout)
		}
	}
}

func (s *Server) onWatchdogTimeout() {
	s.watchdogMu.Lock()
	if s.hub.ClientCount() > 0 {
		s.watchdogMu.Unlock()
		return
	}
	if s.IsTunnelActive() {
		s.log.Info("Watchdog: active tunnel connection in progress, deferring shutdown for 60s...")
		s.watchdogTimer = time.AfterFunc(60*time.Second, s.onWatchdogTimeout)
		s.watchdogMu.Unlock()
		return
	}
	s.watchdogMu.Unlock()

	s.log.Info("Watchdog: 60s without browser connection. Shutting down PlayP2P...")
	s.TriggerShutdown(false)
}

// IsTunnelActive checks if there are any live peer connections or active data tunnels.
func (s *Server) IsTunnelActive() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.hostPeer != nil && s.hostPeer.Stats().Snapshot().ActiveConns > 0 {
		return true
	}
	if s.clientPeer != nil {
		snap := s.clientPeer.Stats().Snapshot()
		if snap.ActiveConns > 0 || snap.Status == "connected" {
			return true
		}
	}
	return false
}

// SetShutdownCallback registers a callback to execute upon server shutdown.
func (s *Server) SetShutdownCallback(fn func()) {
	s.mu.Lock()
	s.onShutdown = fn
	s.mu.Unlock()
}

// TriggerShutdown initiates a clean server shutdown and optionally terminates other instances.
func (s *Server) TriggerShutdown(killAll bool) {
	s.shutdownOnce.Do(func() {
		go func() {
			time.Sleep(250 * time.Millisecond) // Let HTTP response flush
			if killAll {
				s.log.Info("Terminating all other playp2p instances...")
				KillOtherInstances()
			}
			s.Stop()
			s.mu.RLock()
			cb := s.onShutdown
			s.mu.RUnlock()
			if cb != nil {
				cb()
			}
		}()
	})
}

func (s *Server) securityMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 1. DNS Rebinding Protection: Verify Host header matches loopback
		if r.Host != "" && !IsLoopbackHost(r.Host) {
			writeJSONError(w, "Forbidden: Invalid Host header (DNS rebinding protection)", http.StatusForbidden)
			return
		}

		// 2. Cross-Origin Protection: Block untrusted browser origins on API and WebSocket endpoints
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/ws" {
			origin := r.Header.Get("Origin")
			if !IsLoopbackOrigin(origin) {
				writeJSONError(w, "Forbidden: Cross-Origin request denied", http.StatusForbidden)
				return
			}
		}

		next.ServeHTTP(w, r)
	})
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
	mux.HandleFunc("/api/shutdown", s.handleShutdown)
	return s.securityMiddleware(mux)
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

	// Arm startup watchdog: if no browser connects within 2 minutes of launching, shut down
	s.watchdogMu.Lock()
	s.watchdogTimer = time.AfterFunc(2*time.Minute, func() {
		s.watchdogMu.Lock()
		if !s.hasConnected && s.hub.ClientCount() == 0 {
			s.watchdogMu.Unlock()
			s.log.Info("Watchdog: initial startup timeout without browser connection. Shutting down...")
			s.TriggerShutdown(false)
			return
		}
		s.watchdogMu.Unlock()
	})
	s.watchdogMu.Unlock()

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
	s.watchdogMu.Lock()
	if s.watchdogTimer != nil {
		s.watchdogTimer.Stop()
		s.watchdogTimer = nil
	}
	s.watchdogMu.Unlock()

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
