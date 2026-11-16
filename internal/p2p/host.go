package p2p

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/pion/webrtc/v4"
	"playp2p/internal/logger"
)

// HostConfig defines parameters for hosting a game room.
type HostConfig struct {
	GamePort int
	Logger   *logger.Logger
}

// HostPeer manages the host-side P2P WebRTC session and bridges incoming player streams to the local game.
type HostPeer struct {
	cfg        HostConfig
	session    *Session
	stats      *StatsTracker
	codec      *TokenCodec
	log        *logger.Logger
	offerToken string
	mu         sync.RWMutex
}

// NewHostPeer instantiates a new HostPeer.
func NewHostPeer(cfg HostConfig) *HostPeer {
	l := cfg.Logger
	if l == nil {
		l = logger.DefaultLogger
	}
	return &HostPeer{
		cfg:   cfg,
		stats: NewStatsTracker(),
		codec: NewTokenCodec(),
		log:   l,
	}
}

// Init creates the WebRTC session, configures data handlers, and returns the compressed Offer token.
func (h *HostPeer) Init(ctx context.Context) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	session, err := NewSession(ctx, h.log)
	if err != nil {
		return "", fmt.Errorf("init session: %w", err)
	}
	h.session = session

	h.setupControlChannel(session)
	h.setupPlayerChannels(session)
	h.setupStateMonitoring(session)

	offer, err := session.CreateOffer()
	if err != nil {
		_ = session.Close()
		return "", fmt.Errorf("create offer: %w", err)
	}

	token, err := h.codec.Encode(*offer)
	if err != nil {
		_ = session.Close()
		return "", fmt.Errorf("encode token: %w", err)
	}

	h.offerToken = token
	return token, nil
}

// setupControlChannel initializes the dedicated heartbeat channel for latency tracking.
func (h *HostPeer) setupControlChannel(session *Session) {
	ctrlDC, err := session.CreateDataChannel("control")
	if err != nil {
		h.log.Warn("Failed to create control channel: %v", err)
		return
	}

	ctrlDC.OnOpen(func() {
		h.log.P2P("Control channel open. Starting latency monitor...")
		go StartHeartbeat(session.Context(), ctrlDC, h.stats)
	})
}

// setupPlayerChannels listens for incoming player stream channels and bridges them to the local game server.
func (h *HostPeer) setupPlayerChannels(session *Session) {
	session.OnDataChannel(func(dc *webrtc.DataChannel) {
		label := dc.Label()
		if label == "control" {
			return
		}

		h.stats.ConnOpened()
		h.log.Conn("Incoming player connection: %s", label)

		dc.OnOpen(func() {
			gameAddr := fmt.Sprintf("127.0.0.1:%d", h.cfg.GamePort)
			tcpConn, err := net.DialTimeout("tcp", gameAddr, 3*time.Second)
			if err != nil {
				h.log.Error("Failed to connect to local game server (%s): %v", gameAddr, err)
				_ = dc.Close()
				h.stats.ConnClosed()
				return
			}

			h.log.Info("Piping player %s <-> local game server %s", label, gameAddr)
			go func() {
				defer h.stats.ConnClosed()
				PipeDataChannel(session.Context(), tcpConn, dc, h.stats, false)
			}()
		})
	})
}

// setupStateMonitoring updates telemetry on connection state changes.
func (h *HostPeer) setupStateMonitoring(session *Session) {
	session.OnStateChange(func(state webrtc.PeerConnectionState) {
		h.log.P2P("P2P Connection State: %s", state.String())
		h.stats.SetStatus(state.String())
		if state == webrtc.PeerConnectionStateFailed {
			h.log.Warn("P2P hole punching failed. Check Windows Defender Firewall or router NAT settings.")
		}
	})
}

// ConnectRemoteAnswer decodes and applies the player's Answer token to complete hole punching.
func (h *HostPeer) ConnectRemoteAnswer(answerToken string) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.session == nil {
		return ErrSessionNotInitialized
	}

	answer, err := h.codec.Decode(answerToken)
	if err != nil {
		return fmt.Errorf("decode answer token: %w", err)
	}

	return h.session.ApplyRemoteAnswer(*answer)
}

// Stats returns the active statistics tracker.
func (h *HostPeer) Stats() *StatsTracker {
	return h.stats
}

// OfferToken returns the generated offer token.
func (h *HostPeer) OfferToken() string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.offerToken
}

// Close gracefully terminates the host peer and active session.
func (h *HostPeer) Close() error {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.session != nil {
		return h.session.Close()
	}
	return nil
}
