package facade

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/GuilhermePSF/p2p/internal/logger"
	"github.com/GuilhermePSF/p2p/internal/metrics"
	"github.com/GuilhermePSF/p2p/internal/signaling"
	"github.com/GuilhermePSF/p2p/internal/sys"
	"github.com/GuilhermePSF/p2p/internal/tunnel"
)

// HostConfig holds parameters for hosting a P2P tunnel.
type HostConfig struct {
	TargetPort int    `json:"target_port"`
	RoomCode   string `json:"room_code,omitempty"`
	Password   string `json:"password,omitempty"`
}

// JoinConfig holds parameters for joining an existing P2P tunnel.
type JoinConfig struct {
	LocalPort int    `json:"local_port"`
	RoomCode  string `json:"room_code"`
	Password  string `json:"password,omitempty"`
	PeerIP    string `json:"peer_ip,omitempty"`
}

// SessionState represents the current snapshot of the network tunnel.
type SessionState struct {
	Mode        string  `json:"mode"`        // "idle", "hosting", "joined"
	Role        string  `json:"role"`        // "", "host", "player"
	Room        string  `json:"room"`        // e.g. "SOLAR-FALCON-7"
	TargetPort  int     `json:"target_port"` // 25565
	Hostname    string  `json:"hostname"`
	Connected   bool    `json:"connected"`
	RTTMs       int64   `json:"rtt_ms"`
	RXRateKBps  float64 `json:"rx_rate_kbps"`
	TXRateKBps  float64 `json:"tx_rate_kbps"`
	Connections int     `json:"connections"`
}

// Event represents a push notification emitted by the Engine.
type Event struct {
	Type      string       `json:"type"` // "state_changed", "stats", "connected", "disconnected", "error"
	State     SessionState `json:"state"`
	Message   string       `json:"message,omitempty"`
	Timestamp int64        `json:"timestamp"`
}

// Engine defines the UI-agnostic Facade interface for all PlayP2P operations.
type Engine interface {
	// Host initiates hosting a tunnel room.
	Host(ctx context.Context, cfg HostConfig) (*SessionState, error)

	// Join connects to an existing room hosted by a peer.
	Join(ctx context.Context, cfg JoinConfig) (*SessionState, error)

	// Disconnect stops active tunnels and resets the engine to idle.
	Disconnect(ctx context.Context) error

	// Status returns a thread-safe snapshot of the current session state.
	Status() SessionState

	// Subscribe registers an event channel for push notifications. Returns an unsubscribe func.
	Subscribe() (<-chan Event, func())

	// Probe checks if a remote room code is actively advertised on the signaling mesh.
	Probe(ctx context.Context, roomCode string) (bool, int64, error)

	// Shutdown terminates the engine and optionally kills other lingering instances.
	Shutdown(killAll bool) error
}

type defaultEngine struct {
	mu          sync.RWMutex
	log         *logger.Logger
	hostPeer    *tunnel.HostPeer
	clientPeer  *tunnel.ClientPeer
	dhtSignaler *signaling.RoomSignaler
	state       SessionState
	password    string
	generation  int64

	subsMu sync.Mutex
	subs   map[chan Event]struct{}

	cancelHost context.CancelFunc
	cancelJoin context.CancelFunc

	statsTicker  *time.Ticker
	statsStop    chan struct{}
	shutdownOnce sync.Once
}

// NewEngine constructs a new Facade Engine instance.
func NewEngine(l *logger.Logger) Engine {
	if l == nil {
		l = logger.DefaultLogger
	}

	hostname, err := os.Hostname()
	if err != nil || hostname == "" {
		hostname = "PlayP2P-PC"
	}

	e := &defaultEngine{
		log:  l,
		subs: make(map[chan Event]struct{}),
		state: SessionState{
			Mode:       "idle",
			Hostname:   hostname,
			TargetPort: 25565,
		},
		statsStop: make(chan struct{}),
	}

	go e.runStatsLoop()

	return e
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

func (e *defaultEngine) getDHTSignalerLocked() (*signaling.RoomSignaler, error) {
	if e.dhtSignaler != nil {
		return e.dhtSignaler, nil
	}
	s, err := signaling.NewRoomSignaler(e.log)
	if err != nil {
		return nil, err
	}
	e.dhtSignaler = s
	return s, nil
}

func (e *defaultEngine) Host(ctx context.Context, cfg HostConfig) (*SessionState, error) {
	port := cfg.TargetPort
	if port <= 0 || port > 65535 {
		port = 25565
	}

	room := strings.ToUpper(strings.TrimSpace(cfg.RoomCode))
	if room != "" {
		if !isValidRoomCode(room) {
			return nil, fmt.Errorf("invalid room code format: must be alphanumeric, hyphens, or underscores")
		}
	} else {
		room = signaling.GenerateRandomRoomCode()
	}

	e.mu.Lock()
	if e.state.Mode == "joined" {
		e.mu.Unlock()
		return nil, fmt.Errorf("daemon is currently joined to room [%s]. Disconnect first or use a separate daemon instance", e.state.Room)
	}
	e.cleanupLocked()

	hostCtx, cancelHost := context.WithCancel(context.Background())
	e.cancelHost = cancelHost

	hp := tunnel.NewHostPeer(tunnel.HostConfig{
		TargetPort: port,
		Logger:     e.log,
		OnConnect: func() {
			e.handlePeerConnect()
		},
		OnDisconnect: func() {
			e.handlePeerDisconnect()
		},
		OnTargetRefused: func(targetPort int, err error) {
			e.mu.RLock()
			st := e.state
			e.mu.RUnlock()
			e.broadcast(Event{
				Type:      "target_refused",
				State:     st,
				Message:   fmt.Sprintf("cannot connect to local port %d (%v)", targetPort, err),
				Timestamp: time.Now().Unix(),
			})
		},
	})
	e.hostPeer = hp

	signaler, err := e.getDHTSignalerLocked()
	if err != nil {
		e.mu.Unlock()
		return nil, fmt.Errorf("failed to initialize BitTorrent DHT: %w", err)
	}

	e.state.Mode = "hosting"
	e.state.Role = "host"
	e.state.Room = room
	e.state.TargetPort = port
	e.password = cfg.Password
	e.state.Connected = false
	e.state.Connections = 0
	e.state.RTTMs = 0
	e.state.RXRateKBps = 0
	e.state.TXRateKBps = 0

	stateCopy := e.state
	e.mu.Unlock()
	e.broadcast(Event{Type: "state_changed", State: stateCopy, Timestamp: time.Now().Unix()})

	token, err := hp.Init(ctx)
	if err != nil {
		_ = e.Disconnect(context.Background())
		return nil, fmt.Errorf("failed to initialize host peer: %w", err)
	}

	if err := signaler.PublishOffer(ctx, room, cfg.Password, token); err != nil {
		_ = e.Disconnect(context.Background())
		return nil, fmt.Errorf("failed to publish offer to DHT: %w", err)
	}

	// Background worker waiting for remote answer tokens
	go func(targetRoom, password string, peer *tunnel.HostPeer, ctx context.Context) {
		var lastAnswer string
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}

			waitCtx, waitCancel := context.WithTimeout(ctx, 5*time.Minute)
			ans, err := signaler.WaitForAnswer(waitCtx, targetRoom, password)
			waitCancel()

			if err != nil {
				if ctx.Err() != nil {
					return
				}
				continue
			}

			if ans == lastAnswer {
				time.Sleep(2 * time.Second)
				continue
			}

			// Re-acquire lock and verify hostPeer hasn't been replaced/closed
			e.mu.Lock()
			if e.hostPeer != peer {
				e.mu.Unlock()
				return
			}
			e.mu.Unlock()

			if err := peer.ConnectRemoteAnswer(ans); err != nil {
				e.log.Warn("Applying answer notice: %v", err)
			} else {
				lastAnswer = ans
				e.log.Info("Player answer applied! Direct WebRTC peer handshake active.")
			}

			time.Sleep(2 * time.Second)
		}
	}(room, cfg.Password, hp, hostCtx)

	e.mu.RLock()
	current := e.state
	e.mu.RUnlock()
	return &current, nil
}

func (e *defaultEngine) Join(ctx context.Context, cfg JoinConfig) (*SessionState, error) {
	port := cfg.LocalPort
	if port <= 0 || port > 65535 {
		port = 25565
	}

	room := strings.ToUpper(strings.TrimSpace(cfg.RoomCode))
	if !isValidRoomCode(room) {
		return nil, fmt.Errorf("invalid room code format: must be alphanumeric, hyphens, or underscores")
	}

	e.mu.Lock()
	if e.state.Mode == "hosting" {
		e.mu.Unlock()
		return nil, fmt.Errorf("daemon is currently hosting room [%s]. Disconnect first or use a separate daemon instance", e.state.Room)
	}
	e.cleanupLocked()
	joinGeneration := e.generation

	signaler, err := e.getDHTSignalerLocked()
	if err != nil {
		e.mu.Unlock()
		return nil, fmt.Errorf("failed to initialize BitTorrent DHT: %w", err)
	}

	e.state.Mode = "joined"
	e.state.Role = "player"
	e.state.Room = room
	e.state.TargetPort = port
	e.state.Connected = false
	e.state.Connections = 0
	e.state.RTTMs = 0
	e.state.RXRateKBps = 0
	e.state.TXRateKBps = 0

	stateCopy := e.state
	e.mu.Unlock()
	e.broadcast(Event{Type: "state_changed", State: stateCopy, Timestamp: time.Now().Unix()})

	// Locate offer on the signaling mesh (up to 60s timeout)
	dhtCtx, cancelDHT := context.WithTimeout(ctx, 60*time.Second)
	defer cancelDHT()

	var peerIPs []string
	if strings.TrimSpace(cfg.PeerIP) != "" {
		peerIPs = append(peerIPs, strings.TrimSpace(cfg.PeerIP))
	}

	offerToken, err := signaler.GetOffer(dhtCtx, room, cfg.Password, peerIPs...)
	if err != nil {
		_ = e.Disconnect(context.Background())
		return nil, fmt.Errorf("room [%s] not found on network: %w", room, err)
	}

	// The tunnel must outlive this request's ctx (which may carry a short
	// caller-side timeout, e.g. the GUI's 65s join deadline) — decoupled here
	// the same way Host() decouples hostCtx, so the session doesn't get torn
	// down the moment Join() returns.
	joinCtx, cancelJoin := context.WithCancel(context.Background())

	e.mu.Lock()
	// Verify generation hasn't changed (concurrent Disconnect didn't occur)
	if e.generation != joinGeneration {
		e.mu.Unlock()
		cancelJoin()
		return nil, fmt.Errorf("join operation cancelled: engine state changed during offer retrieval")
	}
	e.cancelJoin = cancelJoin
	cp := tunnel.NewClientPeer(tunnel.ClientConfig{
		LocalPort:  port,
		OfferToken: offerToken,
		Logger:     e.log,
		OnConnect: func() {
			e.handlePeerConnect()
		},
		OnDisconnect: func() {
			e.handlePeerDisconnect()
		},
	})
	e.clientPeer = cp
	e.mu.Unlock()

	ansToken, err := cp.Init(joinCtx)
	if err != nil {
		_ = e.Disconnect(context.Background())
		return nil, fmt.Errorf("failed to initialize client peer: %w", err)
	}

	if err := signaler.PublishAnswer(ctx, room, cfg.Password, ansToken, peerIPs...); err != nil {
		e.log.Warn("Failed to announce answer to DHT: %v", err)
	}

	e.mu.RLock()
	st := e.state
	e.mu.RUnlock()

	return &st, nil
}

func (e *defaultEngine) Disconnect(ctx context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.cleanupLocked()
	e.state.Mode = "idle"
	e.state.Role = ""
	e.state.Room = ""
	e.state.Connected = false
	e.state.Connections = 0
	e.state.RTTMs = 0
	e.state.RXRateKBps = 0
	e.state.TXRateKBps = 0

	st := e.state
	go e.broadcast(Event{Type: "disconnected", State: st, Message: "Disconnected", Timestamp: time.Now().Unix()})
	return nil
}

func (e *defaultEngine) cleanupLocked() {
	e.generation++
	if e.cancelHost != nil {
		e.cancelHost()
		e.cancelHost = nil
	}
	if e.cancelJoin != nil {
		e.cancelJoin()
		e.cancelJoin = nil
	}
	if e.hostPeer != nil {
		e.hostPeer.Close()
		e.hostPeer = nil
	}
	if e.clientPeer != nil {
		e.clientPeer.Close()
		e.clientPeer = nil
	}
}

func (e *defaultEngine) Status() SessionState {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.state
}

func (e *defaultEngine) Subscribe() (<-chan Event, func()) {
	ch := make(chan Event, 64)
	e.subsMu.Lock()
	e.subs[ch] = struct{}{}
	e.subsMu.Unlock()

	// Immediately push current state
	e.mu.RLock()
	st := e.state
	e.mu.RUnlock()
	ch <- Event{Type: "state_changed", State: st, Timestamp: time.Now().Unix()}

	unsub := func() {
		e.subsMu.Lock()
		_, exists := e.subs[ch]
		if exists {
			delete(e.subs, ch)
		}
		e.subsMu.Unlock()
		if exists {
			close(ch)
		}
	}

	return ch, unsub
}

func (e *defaultEngine) broadcast(ev Event) {
	e.subsMu.Lock()
	defer e.subsMu.Unlock()

	for ch := range e.subs {
		func() {
			defer func() {
				if recover() != nil {
					// Channel was closed; skip this subscriber
				}
			}()
			select {
			case ch <- ev:
			default:
				// Non-blocking drop if consumer buffer is saturated
			}
		}()
	}
}

func (e *defaultEngine) runStatsLoop() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-e.statsStop:
			return
		case <-ticker.C:
			e.mu.Lock()
			if !e.state.Connected {
				e.mu.Unlock()
				continue
			}

			var tracker *metrics.StatsTracker
			if e.hostPeer != nil {
				tracker = e.hostPeer.Stats()
			} else if e.clientPeer != nil {
				tracker = e.clientPeer.Stats()
			}

			if tracker != nil {
				tracker.Tick()
				snap := tracker.Snapshot()
				e.state.RXRateKBps = snap.DownstreamRate / 1024.0
				e.state.TXRateKBps = snap.UpstreamRate / 1024.0
				e.state.RTTMs = snap.PingMs
			}

			st := e.state
			e.mu.Unlock()

			e.broadcast(Event{Type: "stats", State: st, Timestamp: time.Now().Unix()})
		}
	}
}

func (e *defaultEngine) Shutdown(killAll bool) error {
	e.shutdownOnce.Do(func() {
		_ = e.Disconnect(context.Background())

		e.mu.Lock()
		if e.dhtSignaler != nil {
			e.dhtSignaler.Close()
			e.dhtSignaler = nil
		}
		e.mu.Unlock()

		close(e.statsStop)
	})

	if killAll {
		sys.KillOtherInstances()
	}

	return nil
}

func (e *defaultEngine) handlePeerConnect() {
	e.mu.Lock()
	if e.state.Connected {
		e.mu.Unlock()
		return
	}
	e.state.Connected = true
	e.state.Connections = 1
	st := e.state
	e.mu.Unlock()

	e.log.Info("Peer connected! Direct P2P tunnel active.")
	e.broadcast(Event{Type: "connected", State: st, Message: "Connected to peer", Timestamp: time.Now().Unix()})
}

func (e *defaultEngine) handlePeerDisconnect() {
	e.mu.Lock()
	if !e.state.Connected {
		e.mu.Unlock()
		return
	}
	e.state.Connected = false
	e.state.Connections = 0
	e.state.RTTMs = -1
	st := e.state
	mode := e.state.Mode
	room := e.state.Room
	hp := e.hostPeer
	signaler := e.dhtSignaler
	password := e.password
	e.mu.Unlock()

	e.log.Info("Peer disconnected. Tunnel inactive.")
	e.broadcast(Event{Type: "disconnected", State: st, Message: "Peer disconnected", Timestamp: time.Now().Unix()})

	// If hosting, automatically re-arm the host peer so new/retrying players can connect
	if mode == "hosting" && hp != nil && signaler != nil {
		go func() {
			e.log.Info("Re-arming host peer session for room [%s]...", room)
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			newToken, err := hp.Reset(ctx)
			if err != nil {
				e.log.Warn("Re-arm host session error: %v", err)
				return
			}
			if err := signaler.PublishOffer(ctx, room, password, newToken); err != nil {
				e.log.Warn("Re-publish offer error: %v", err)
				return
			}
			e.log.Info("Host peer successfully re-armed! Ready for next player connection.")
		}()
	}
}

func (e *defaultEngine) Probe(ctx context.Context, roomCode string) (bool, int64, error) {
	room := strings.ToUpper(strings.TrimSpace(roomCode))
	if !isValidRoomCode(room) {
		return false, 0, fmt.Errorf("invalid room code format: must be alphanumeric, hyphens, or underscores")
	}

	e.mu.Lock()
	signaler, err := e.getDHTSignalerLocked()
	if err != nil {
		e.mu.Unlock()
		return false, 0, fmt.Errorf("failed to initialize signaling: %w", err)
	}
	e.mu.Unlock()

	start := time.Now()
	token, err := signaler.GetOffer(ctx, room, "")
	latencyMs := time.Since(start).Milliseconds()

	if err != nil {
		return false, latencyMs, err
	}
	if token == "" {
		return false, latencyMs, fmt.Errorf("room offer not found")
	}

	return true, latencyMs, nil
}
