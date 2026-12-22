package tunnel

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/GuilhermePSF/p2p/internal/logger"
	"github.com/GuilhermePSF/p2p/internal/metrics"
	"github.com/GuilhermePSF/p2p/internal/protocol"
	"github.com/pion/webrtc/v4"
)

// HostPeer manages the host-side P2P WebRTC session and bridges incoming player streams to the local service.
type HostPeer struct {
	cfg        HostConfig
	session    *Session
	stats      *metrics.StatsTracker
	codec      *protocol.TokenCodec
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
		stats: metrics.NewStatsTracker(),
		codec: protocol.NewTokenCodec(),
		log:   l,
	}
}

// Reset closes any active session, creates a fresh WebRTC session, and returns a newly generated Offer token.
func (h *HostPeer) Reset(ctx context.Context) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.session != nil {
		if err := h.session.Close(); err != nil {
			h.log.Debug("Closing previous host session: %v", err)
		}
		h.session = nil
	}

	session, err := NewSession(ctx, h.log)
	if err != nil {
		return "", fmt.Errorf("init session: %w", err)
	}
	h.session = session

	h.setupControlChannel(session)
	h.setupPlayerChannels(session)
	monitorConnectionState(session, h.stats, h.log, h.cfg.OnConnect, h.cfg.OnDisconnect)

	offer, err := session.CreateOffer()
	if err != nil {
		if cerr := session.Close(); cerr != nil {
			h.log.Debug("Closing host session after offer error: %v", cerr)
		}
		return "", fmt.Errorf("create offer: %w", err)
	}

	token, err := h.codec.Encode(*offer)
	if err != nil {
		if cerr := session.Close(); cerr != nil {
			h.log.Debug("Closing host session after encode error: %v", cerr)
		}
		return "", fmt.Errorf("encode token: %w", err)
	}

	h.offerToken = token
	return token, nil
}

// Init creates the WebRTC session, configures data handlers, and returns the compressed Offer token.
func (h *HostPeer) Init(ctx context.Context) (string, error) {
	return h.Reset(ctx)
}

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

func (h *HostPeer) setupPlayerChannels(session *Session) {
	session.OnDataChannel(func(dc *webrtc.DataChannel) {
		label := dc.Label()
		if label == "control" {
			return
		}

		h.stats.ConnOpened()
		h.log.Conn("Incoming player connection: %s", label)

		eb := newEarlyBuffer(dc, func() {
			h.log.Warn("Initial player message queue saturated before TCP socket connected")
		})

		dc.OnOpen(func() {
			tcpConn, targetAddr, err := h.dialLocalTarget(session.Context())
			if err != nil {
				h.handleTargetRefused(dc, eb, targetAddr, err)
				return
			}

			h.log.Info("Piping player %s <-> local target %s", label, targetAddr)
			go func() {
				defer h.stats.ConnClosed()
				PipeDataChannelWithInitial(session.Context(), tcpConn, dc, h.stats, false, eb.drain())
			}()
		})
	})
}

func (h *HostPeer) dialLocalTarget(ctx context.Context) (net.Conn, string, error) {
	dialer := &net.Dialer{Timeout: 2 * time.Second}
	targetAddr := fmt.Sprintf("127.0.0.1:%d", h.cfg.TargetPort)
	tcpConn, err := dialer.DialContext(ctx, "tcp", targetAddr)
	if err == nil {
		return tcpConn, targetAddr, nil
	}
	// Fallback to IPv6 loopback in case the local service binds only [::1].
	targetAddr6 := fmt.Sprintf("[::1]:%d", h.cfg.TargetPort)
	if conn6, err6 := dialer.DialContext(ctx, "tcp", targetAddr6); err6 == nil {
		return conn6, targetAddr6, nil
	}
	return nil, targetAddr, err
}

func (h *HostPeer) handleTargetRefused(dc *webrtc.DataChannel, eb *earlyBuffer, targetAddr string, dialErr error) {
	h.log.Error("Failed to connect to local target (%s): %v", targetAddr, dialErr)
	if h.cfg.OnTargetRefused != nil {
		h.cfg.OnTargetRefused(h.cfg.TargetPort, dialErr)
	}

	preBuffered := eb.drainWaitFirst(200 * time.Millisecond)
	if looksLikeHTTP(preBuffered) {
		errMsg := fmt.Sprintf("HTTP/1.1 502 Bad Gateway\r\nContent-Type: text/plain; charset=utf-8\r\nConnection: close\r\n\r\np2p Gateway: Cannot connect to local target port %d on host (connection refused).\nEnsure the target service is running on the host.\n", h.cfg.TargetPort)
		if err := dc.Send([]byte(errMsg)); err != nil {
			h.log.Debug("Failed to send 502 response on %s: %v", dc.Label(), err)
		} else {
			time.Sleep(50 * time.Millisecond) // Allow SCTP flush before close.
		}
	}

	if err := dc.Close(); err != nil {
		h.log.Debug("Failed to close refused data channel %s: %v", dc.Label(), err)
	}
	h.stats.ConnClosed()
}

func looksLikeHTTP(packets [][]byte) bool {
	if len(packets) == 0 || len(packets[0]) < 3 {
		return false
	}
	lead := string(packets[0][:min(10, len(packets[0]))])
	for _, method := range []string{"GET ", "POST", "HEAD", "PUT ", "DELE", "OPTI"} {
		if strings.HasPrefix(lead, method) {
			return true
		}
	}
	return false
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
func (h *HostPeer) Stats() *metrics.StatsTracker { return h.stats }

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
