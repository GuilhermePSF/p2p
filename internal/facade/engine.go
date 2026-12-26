package facade

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/GuilhermePSF/p2p/internal/logger"
	"github.com/GuilhermePSF/p2p/internal/signaling"
	"github.com/GuilhermePSF/p2p/internal/tunnel"
)

const defaultPort = 25565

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

// SessionState is a thread-safe snapshot of the current session.
type SessionState struct {
	Mode        string  `json:"mode"` // "idle", "hosting", "joined"
	Role        string  `json:"role"` // "", "host", "player"
	Room        string  `json:"room"`
	TargetPort  int     `json:"target_port"`
	Hostname    string  `json:"hostname"`
	Connected   bool    `json:"connected"`
	RTTMs       int64   `json:"rtt_ms"`
	RXRateKBps  float64 `json:"rx_rate_kbps"`
	TXRateKBps  float64 `json:"tx_rate_kbps"`
	Connections int     `json:"connections"`
}

// Event is a push notification emitted by the Engine.
type Event struct {
	Type      string       `json:"type"` // "state_changed", "stats", "connected", "disconnected", "target_refused"
	State     SessionState `json:"state"`
	Message   string       `json:"message,omitempty"`
	Timestamp int64        `json:"timestamp"`
}

// Engine is the UI-agnostic facade driving the CLI and GUI in-process.
type Engine interface {
	Host(ctx context.Context, cfg HostConfig) (*SessionState, error)
	Join(ctx context.Context, cfg JoinConfig) (*SessionState, error)
	Disconnect(ctx context.Context) error
	Status() SessionState
	Subscribe() (<-chan Event, func())
	Probe(ctx context.Context, roomCode, password string) (bool, int64, error)
	Shutdown() error
}

type defaultEngine struct {
	mu       sync.RWMutex
	log      *logger.Logger
	signaler *signaling.RoomSignaler
	peer     tunnel.TunnelPeer
	// Wait until rearmHost rotates to a new offer or session ends.
	rearmCh    chan struct{}
	cancel     context.CancelFunc
	waitCancel context.CancelFunc
	offerToken string
	gen        uint64
	password   string
	state      SessionState

	events       *broadcaster
	statsStop    chan struct{}
	shutdownOnce sync.Once
}

// NewEngine constructs a new in-process Engine.
func NewEngine(l *logger.Logger) Engine {
	if l == nil {
		l = logger.DefaultLogger
	}
	hostname, err := os.Hostname()
	if err != nil {
		l.Debug("Failed to read hostname: %v", err)
		hostname = "p2p-pc"
	} else if hostname == "" {
		hostname = "p2p-pc"
	}

	e := &defaultEngine{
		log:    l,
		events: newBroadcaster(),
		state: SessionState{
			Mode:       "idle",
			Hostname:   hostname,
			TargetPort: defaultPort,
		},
		rearmCh:   make(chan struct{}, 1),
		statsStop: make(chan struct{}),
	}
	go e.runStatsLoop()
	return e
}

func (e *defaultEngine) Host(ctx context.Context, cfg HostConfig) (*SessionState, error) {
	port := normalizePort(cfg.TargetPort)
	room, err := normalizeRoom(cfg.RoomCode, true)
	if err != nil {
		return nil, err
	}

	e.mu.Lock()
	if e.state.Mode == "joined" {
		active := e.state.Room
		e.mu.Unlock()
		return nil, fmt.Errorf("engine is already joined to room [%s]; disconnect first", active)
	}
	e.teardownLocked()
	gen := e.gen

	signaler, err := e.getSignalerLocked()
	if err != nil {
		e.mu.Unlock()
		return nil, fmt.Errorf("init signaling: %w", err)
	}

	hostCtx, cancelHost := context.WithCancel(context.WithoutCancel(ctx))
	e.cancel = cancelHost
	e.password = cfg.Password

	onConnect, onDisconnect := e.peerCallbacks(hostCtx, gen)
	hp := tunnel.NewHostPeer(tunnel.HostConfig{
		TargetPort:   port,
		Logger:       e.log,
		OnConnect:    onConnect,
		OnDisconnect: onDisconnect,
		OnTargetRefused: func(targetPort int, dialErr error) {
			e.emit("target_refused", fmt.Sprintf("cannot connect to local port %d (%v)", targetPort, dialErr))
		},
	})
	e.peer = hp

	e.resetStateLocked()
	e.state.Mode = "hosting"
	e.state.Role = "host"
	e.state.Room = room
	e.state.TargetPort = port
	st := e.state
	e.mu.Unlock()

	e.events.publish(newEvent("state_changed", &st, ""))

	token, err := hp.Init(ctx)
	if err != nil {
		e.failSetup(gen, "init host peer", err)
		return nil, fmt.Errorf("init host peer: %w", err)
	}
	e.mu.Lock()
	if e.gen != gen {
		e.mu.Unlock()
		return nil, fmt.Errorf("host canceled: session state changed during init")
	}
	e.offerToken = token
	e.mu.Unlock()
	if err := signaler.PublishOffer(ctx, room, cfg.Password, token); err != nil {
		e.failSetup(gen, "publish offer", err)
		return nil, fmt.Errorf("publish offer: %w", err)
	}

	go e.runAnswerLoop(hostCtx, gen, room, cfg.Password, hp, signaler)

	return e.statusPtr(), nil
}

func (e *defaultEngine) Join(ctx context.Context, cfg JoinConfig) (*SessionState, error) {
	port := normalizePort(cfg.LocalPort)
	room, err := normalizeRoom(cfg.RoomCode, false)
	if err != nil {
		return nil, err
	}

	e.mu.Lock()
	if e.state.Mode == "hosting" {
		active := e.state.Room
		e.mu.Unlock()
		return nil, fmt.Errorf("engine is already hosting room [%s]; disconnect first", active)
	}
	e.teardownLocked()
	gen := e.gen

	signaler, err := e.getSignalerLocked()
	if err != nil {
		e.mu.Unlock()
		return nil, fmt.Errorf("init signaling: %w", err)
	}

	e.resetStateLocked()
	e.state.Mode = "joined"
	e.state.Role = "player"
	e.state.Room = room
	e.state.TargetPort = port
	st := e.state
	e.mu.Unlock()

	e.events.publish(newEvent("state_changed", &st, ""))

	var peerIPs []string
	if ip := strings.TrimSpace(cfg.PeerIP); ip != "" {
		peerIPs = append(peerIPs, ip)
	}

	offerCtx, cancelOffer := context.WithTimeout(ctx, 60*time.Second)
	offerToken, err := signaler.GetOffer(offerCtx, room, cfg.Password, peerIPs...)
	cancelOffer()
	if err != nil {
		e.failSetup(gen, "resolve offer", err)
		return nil, fmt.Errorf("room [%s] not found on network: %w", room, err)
	}

	// Decouple tunnel lifetime from the caller's join timeout.
	joinCtx, cancelJoin := context.WithCancel(context.WithoutCancel(ctx))

	e.mu.Lock()
	if e.gen != gen {
		e.mu.Unlock()
		cancelJoin()
		return nil, fmt.Errorf("join canceled: session state changed during offer lookup")
	}
	onConnect, onDisconnect := e.peerCallbacks(joinCtx, gen)
	cp := tunnel.NewClientPeer(tunnel.ClientConfig{
		LocalPort:    port,
		OfferToken:   offerToken,
		Logger:       e.log,
		OnConnect:    onConnect,
		OnDisconnect: onDisconnect,
	})
	e.cancel = cancelJoin
	e.peer = cp
	e.mu.Unlock()

	ansToken, err := cp.Init(joinCtx)
	if err != nil {
		e.failSetup(gen, "init client peer", err)
		return nil, fmt.Errorf("init client peer: %w", err)
	}

	// Reflect any fallback port selected by ClientPeer and abort if canceled/superseded.
	e.mu.Lock()
	if e.gen != gen {
		e.mu.Unlock()
		return nil, fmt.Errorf("join canceled: session state changed during init")
	}
	e.state.TargetPort = cp.BoundPort()
	e.mu.Unlock()

	if err := signaler.PublishAnswerForOffer(ctx, room, cfg.Password, offerToken, ansToken, peerIPs...); err != nil {
		e.log.Warn("Failed to publish answer: %v", err)
	}

	return e.statusPtr(), nil
}

func (e *defaultEngine) Disconnect(_ context.Context) error {
	e.mu.Lock()
	e.teardownLocked()
	e.resetStateLocked()
	st := e.state
	e.mu.Unlock()

	e.events.publish(newEvent("disconnected", &st, "Disconnected"))
	return nil
}

func (e *defaultEngine) Status() SessionState {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.state
}

func (e *defaultEngine) Subscribe() (ch <-chan Event, unsub func()) {
	st := e.Status()
	return e.events.subscribe(newEvent("state_changed", &st, ""))
}

func (e *defaultEngine) Probe(ctx context.Context, roomCode, password string) (active bool, latencyMs int64, err error) {
	room, err := normalizeRoom(roomCode, false)
	if err != nil {
		return false, 0, err
	}

	e.mu.Lock()
	signaler, err := e.getSignalerLocked()
	e.mu.Unlock()
	if err != nil {
		return false, 0, fmt.Errorf("init signaling: %w", err)
	}

	start := time.Now()
	token, err := signaler.GetOffer(ctx, room, password)
	latencyMs = time.Since(start).Milliseconds()
	if err != nil {
		return false, latencyMs, err
	}
	if token == "" {
		return false, latencyMs, fmt.Errorf("room offer not found")
	}
	return true, latencyMs, nil
}

func (e *defaultEngine) Shutdown() error {
	var shutdownErr error
	e.shutdownOnce.Do(func() {
		if err := e.Disconnect(context.Background()); err != nil {
			shutdownErr = err
		}

		e.mu.Lock()
		sig := e.signaler
		e.signaler = nil
		e.mu.Unlock()

		if sig != nil {
			if err := sig.Close(); err != nil {
				e.log.Debug("Closing signaler: %v", err)
				if shutdownErr == nil {
					shutdownErr = err
				}
			}
		}
		close(e.statsStop)
	})
	return shutdownErr
}

func (e *defaultEngine) peerCallbacks(sessionCtx context.Context, gen uint64) (onConnect, onDisconnect func()) {
	onConnect = func() {
		e.mu.Lock()
		if e.gen != gen || e.state.Connected {
			e.mu.Unlock()
			return
		}
		e.state.Connected = true
		e.state.Connections = 1
		st := e.state
		e.mu.Unlock()

		e.log.Info("Peer connected! Direct P2P tunnel active.")
		e.events.publish(newEvent("connected", &st, "Connected to peer"))
	}

	onDisconnect = func() {
		e.mu.Lock()
		if e.gen != gen || !e.state.Connected {
			e.mu.Unlock()
			return
		}
		e.state.Connected = false
		e.state.Connections = 0
		e.state.RTTMs = -1
		st := e.state
		hp, isHost := e.peer.(*tunnel.HostPeer)
		sig := e.signaler
		pwd := e.password
		e.mu.Unlock()

		e.log.Info("Peer disconnected. Tunnel inactive.")
		e.events.publish(newEvent("disconnected", &st, "Peer disconnected"))

		if st.Mode == "hosting" && isHost && hp != nil && sig != nil {
			go e.rearmHost(sessionCtx, gen, st.Room, pwd, hp, sig)
		}
	}
	return onConnect, onDisconnect
}

func (e *defaultEngine) rearmHost(parentCtx context.Context, gen uint64, room, password string, hp *tunnel.HostPeer, sig *signaling.RoomSignaler) {
	e.log.Info("Re-arming host session for room [%s]...", room)
	ctx, cancel := context.WithTimeout(parentCtx, 15*time.Second)
	defer cancel()

	e.mu.RLock()
	stillActive := e.gen == gen && e.peer == hp
	e.mu.RUnlock()
	if !stillActive {
		return
	}

	newToken, err := hp.Reset(ctx)
	if err != nil {
		e.log.Warn("Re-arm host session error: %v", err)
		return
	}

	// Re-check generation before publishing so a concurrent Disconnect never leaves a zombie offer.
	e.mu.Lock()
	stillActive = e.gen == gen && e.peer == hp
	if stillActive {
		e.offerToken = newToken
		if e.waitCancel != nil {
			e.waitCancel()
			e.waitCancel = nil
		}
		select {
		case e.rearmCh <- struct{}{}:
		default:
		}
	}
	e.mu.Unlock()
	if !stillActive {
		return
	}

	if err := sig.PublishOffer(ctx, room, password, newToken); err != nil {
		e.log.Warn("Re-publish offer error: %v", err)
		return
	}
	e.log.Info("Host re-armed and ready for next connection.")
}

func (e *defaultEngine) runAnswerLoop(ctx context.Context, gen uint64, room, password string, hp *tunnel.HostPeer, sig *signaling.RoomSignaler) {
	for ctx.Err() == nil {
		waitCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		e.mu.Lock()
		if e.gen != gen || e.peer != hp {
			e.mu.Unlock()
			cancel()
			return
		}
		offerToken := e.offerToken
		e.waitCancel = cancel
		e.mu.Unlock()

		ans, err := sig.WaitForAnswerForOffer(waitCtx, room, password, offerToken)
		cancel()
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			continue
		}

		e.mu.RLock()
		stillActive := e.gen == gen && e.peer == hp && e.offerToken == offerToken
		e.mu.RUnlock()
		if !stillActive {
			continue
		}
		if err := hp.ConnectRemoteAnswer(ans); err != nil {
			e.log.Warn("Applying answer notice: %v", err)
			if !sleepOrRearm(ctx, e.rearmCh, 2*time.Second) {
				return
			}
			continue
		}
		e.log.Info("Peer answer applied! Direct WebRTC handshake active.")

		// Stop polling WSS/DHT until rearmHost rotates to a fresh offer.
		select {
		case <-ctx.Done():
			return
		case <-e.rearmCh:
		}
	}
}

func sleepOrRearm(ctx context.Context, rearmCh <-chan struct{}, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-rearmCh:
		return true
	case <-t.C:
		return true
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
			if !e.state.Connected || e.peer == nil {
				e.mu.Unlock()
				continue
			}
			tracker := e.peer.Stats()
			if tracker != nil {
				tracker.Tick()
				snap := tracker.Snapshot()
				e.state.RXRateKBps = snap.DownstreamRate / 1024.0
				e.state.TXRateKBps = snap.UpstreamRate / 1024.0
				e.state.RTTMs = snap.PingMs
			}
			st := e.state
			e.mu.Unlock()

			e.events.publish(newEvent("stats", &st, ""))
		}
	}
}

func (e *defaultEngine) getSignalerLocked() (*signaling.RoomSignaler, error) {
	if e.signaler != nil {
		return e.signaler, nil
	}
	s, err := signaling.NewRoomSignaler(e.log)
	if err != nil {
		return nil, err
	}
	e.signaler = s
	return s, nil
}

func (e *defaultEngine) teardownLocked() {
	e.gen++
	if e.waitCancel != nil {
		e.waitCancel()
		e.waitCancel = nil
	}
	if e.cancel != nil {
		e.cancel()
		e.cancel = nil
	}
	if e.signaler != nil && e.state.Mode == "hosting" && e.state.Room != "" {
		e.signaler.CancelOffer(e.state.Room)
	}
	if e.peer != nil {
		if err := e.peer.Close(); err != nil {
			e.log.Debug("Closing peer during teardown: %v", err)
		}
		e.peer = nil
	}
	e.offerToken = ""
	e.password = ""
}

func (e *defaultEngine) resetStateLocked() {
	e.state.Mode = "idle"
	e.state.Role = ""
	e.state.Room = ""
	e.state.Connected = false
	e.state.Connections = 0
	e.state.RTTMs = 0
	e.state.RXRateKBps = 0
	e.state.TXRateKBps = 0
}

func (e *defaultEngine) failSetup(gen uint64, stage string, cause error) {
	e.log.Debug("Setup failed at %s: %v", stage, cause)
	e.mu.Lock()
	if e.gen != gen {
		e.mu.Unlock()
		return
	}
	e.teardownLocked()
	e.resetStateLocked()
	st := e.state
	e.mu.Unlock()
	e.events.publish(newEvent("disconnected", &st, "Disconnected"))
}

func (e *defaultEngine) emit(evType, msg string) {
	st := e.Status()
	e.events.publish(newEvent(evType, &st, msg))
}

func (e *defaultEngine) statusPtr() *SessionState {
	st := e.Status()
	return &st
}

func newEvent(evType string, st *SessionState, msg string) *Event {
	return &Event{Type: evType, State: *st, Message: msg, Timestamp: time.Now().Unix()}
}

func normalizePort(port int) int {
	if port <= 0 || port > 65535 {
		return defaultPort
	}
	return port
}

func normalizeRoom(roomCode string, allowAuto bool) (string, error) {
	if allowAuto && strings.TrimSpace(roomCode) == "" {
		return signaling.GenerateRandomRoomCode(), nil
	}
	return signaling.SanitizeRoomCode(roomCode)
}
