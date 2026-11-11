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

type HostConfig struct {
	GamePort int
	Logger   *logger.Logger
}

type HostPeer struct {
	cfg        HostConfig
	pc         *webrtc.PeerConnection
	stats      *StatsTracker
	log        *logger.Logger
	ctx        context.Context
	cancel     context.CancelFunc
	offerToken string
	mu         sync.RWMutex
}

func NewHostPeer(cfg HostConfig) *HostPeer {
	l := cfg.Logger
	if l == nil {
		l = logger.DefaultLogger
	}
	return &HostPeer{
		cfg:   cfg,
		stats: NewStatsTracker(),
		log:   l,
	}
}

// Init creates the peer connection, gathers ICE candidates, and produces the Offer token.
func (h *HostPeer) Init(ctx context.Context) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.ctx, h.cancel = context.WithCancel(ctx)

	pc, err := NewPeerConnection(EngineConfig{Logger: h.log})
	if err != nil {
		return "", fmt.Errorf("create peer connection: %w", err)
	}
	h.pc = pc

	// Control channel for latency monitoring
	ctrlDC, err := pc.CreateDataChannel("control", nil)
	if err != nil {
		_ = pc.Close()
		return "", fmt.Errorf("create control channel: %w", err)
	}

	ctrlDC.OnOpen(func() {
		h.log.P2P("Control channel open. Starting latency monitor...")
		go MeasurePing(h.ctx, ctrlDC, h.stats)
	})

	// Handle incoming game data channels from players
	pc.OnDataChannel(func(dc *webrtc.DataChannel) {
		label := dc.Label()
		if label == "control" {
			return
		}

		h.stats.ConnOpened()
		h.log.Conn("Incoming player connection: %s", label)

		dc.OnOpen(func() {
			gameAddr := fmt.Sprintf("127.0.0.1:%d", h.cfg.GamePort)
			tcpConn, dialErr := net.DialTimeout("tcp", gameAddr, 3*time.Second)
			if dialErr != nil {
				h.log.Error("Failed to connect to local game server (%s): %v", gameAddr, dialErr)
				_ = dc.Close()
				h.stats.ConnClosed()
				return
			}

			h.log.Info("Piping player %s <-> local game server %s", label, gameAddr)

			go func() {
				defer h.stats.ConnClosed()
				PipeDataChannel(h.ctx, tcpConn, dc, h.stats, false)
			}()
		})
	})

	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		h.log.P2P("P2P Connection State: %s", state.String())
		h.stats.SetStatus(state.String())
	})

	// Create Offer
	offer, err := pc.CreateOffer(nil)
	if err != nil {
		_ = pc.Close()
		return "", fmt.Errorf("create offer: %w", err)
	}

	gatherComplete := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(offer); err != nil {
		_ = pc.Close()
		return "", fmt.Errorf("set local description: %w", err)
	}

	h.log.Info("Gathering STUN & local ICE candidates...")
	select {
	case <-gatherComplete:
		h.log.Info("ICE candidate gathering complete.")
	case <-time.After(5 * time.Second):
		h.log.Warn("ICE gathering timed out, proceeding with collected candidates.")
	}

	token, err := EncodeSession(*pc.LocalDescription())
	if err != nil {
		_ = pc.Close()
		return "", fmt.Errorf("encode session: %w", err)
	}
	h.offerToken = token
	return token, nil
}

// ConnectRemoteAnswer applies the remote player's answer token.
func (h *HostPeer) ConnectRemoteAnswer(answerToken string) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.pc == nil {
		return fmt.Errorf("peer connection not initialized")
	}

	answer, err := DecodeSession(answerToken)
	if err != nil {
		return fmt.Errorf("decode answer token: %w", err)
	}

	if err := h.pc.SetRemoteDescription(*answer); err != nil {
		return fmt.Errorf("set remote description: %w", err)
	}

	h.log.Info("Answer applied! Hole punching P2P tunnel...")
	return nil
}

func (h *HostPeer) Close() error {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.cancel != nil {
		h.cancel()
	}
	if h.pc != nil {
		return h.pc.Close()
	}
	return nil
}

func (h *HostPeer) Stats() *StatsTracker {
	return h.stats
}

func (h *HostPeer) OfferToken() string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.offerToken
}
