package tunnel

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/webrtc/v4"
	"github.com/GuilhermePSF/p2p/internal/logger"
	"github.com/GuilhermePSF/p2p/internal/metrics"
	"github.com/GuilhermePSF/p2p/internal/protocol"
)

// HostPeer manages the host-side P2P WebRTC session and bridges incoming player streams to the local game.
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
		_ = h.session.Close()
		h.session = nil
	}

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

// Init creates the WebRTC session, configures data handlers, and returns the compressed Offer token.
func (h *HostPeer) Init(ctx context.Context) (string, error) {
	return h.Reset(ctx)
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

		// Set up an incoming message buffer immediately to ensure no initial packets
		// (such as game protocol handshakes) are lost while the local game server socket is connecting.
		msgQueue := make(chan []byte, 128)
		var queueOpen atomic.Bool
		queueOpen.Store(true)

		dc.OnMessage(func(msg webrtc.DataChannelMessage) {
			if queueOpen.Load() {
				dataCopy := make([]byte, len(msg.Data))
				copy(dataCopy, msg.Data)
				select {
				case msgQueue <- dataCopy:
				default:
					h.log.Warn("Initial player message queue saturated before TCP socket connected")
				}
			}
		})

		dc.OnOpen(func() {
			targetAddr := fmt.Sprintf("127.0.0.1:%d", h.cfg.TargetPort)
			tcpConn, err := net.DialTimeout("tcp", targetAddr, 2*time.Second)
			if err != nil {
				// Attempt IPv6 localhost [::1] in case game server bound to IPv6 loopback
				targetAddr6 := fmt.Sprintf("[::1]:%d", h.cfg.TargetPort)
				if conn6, err6 := net.DialTimeout("tcp", targetAddr6, 2*time.Second); err6 == nil {
					tcpConn = conn6
					err = nil
					targetAddr = targetAddr6
				}
			}
			if err != nil {
				h.log.Error("Failed to connect to local game server (%s): %v", targetAddr, err)
				if h.cfg.OnTargetRefused != nil {
					h.cfg.OnTargetRefused(h.cfg.TargetPort, err)
				}
				queueOpen.Store(false)

				// Check if the client's initial packet looks like an HTTP request.
				// If so, return an HTTP 502 Bad Gateway response over the DataChannel
				// before closing, so curl or browser clients receive a clear diagnostic message.
				var preBuffered [][]byte
				for {
					select {
					case b := <-msgQueue:
						preBuffered = append(preBuffered, b)
					default:
						goto drainedRefused
					}
				}
			drainedRefused:
				var isHTTP bool
				if len(preBuffered) > 0 && len(preBuffered[0]) >= 3 {
					lead := string(preBuffered[0][:min(10, len(preBuffered[0]))])
					for _, method := range []string{"GET ", "POST", "HEAD", "PUT ", "DELE", "OPTI"} {
						if strings.HasPrefix(lead, method) {
							isHTTP = true
							break
						}
					}
				}

				if isHTTP {
					errMsg := fmt.Sprintf("HTTP/1.1 502 Bad Gateway\r\nContent-Type: text/plain; charset=utf-8\r\nConnection: close\r\n\r\nPlay2P Gateway: Cannot connect to local target port %d on host (connection refused).\nEnsure the target service is running on the host.\n", h.cfg.TargetPort)
					_ = dc.Send([]byte(errMsg))
					time.Sleep(50 * time.Millisecond) // Allow SCTP flush
				}

				_ = dc.Close()
				h.stats.ConnClosed()
				return
			}

			h.log.Info("Piping player %s <-> local game server %s", label, targetAddr)
			go func() {
				defer h.stats.ConnClosed()
				queueOpen.Store(false)
				var preBuffered [][]byte
				for {
					select {
					case b := <-msgQueue:
						preBuffered = append(preBuffered, b)
					default:
						goto drained
					}
				}
			drained:
				PipeDataChannelWithInitial(session.Context(), tcpConn, dc, h.stats, false, preBuffered)
			}()
		})
	})
}

// setupStateMonitoring updates telemetry on connection state changes.
func (h *HostPeer) setupStateMonitoring(session *Session) {
	session.OnStateChange(func(state webrtc.PeerConnectionState) {
		h.log.P2P("P2P Connection State: %s", state.String())
		h.stats.SetStatus(state.String())
		if state == webrtc.PeerConnectionStateConnected {
			if h.cfg.OnConnect != nil {
				h.cfg.OnConnect()
			}
		}
		// "Disconnected" is a transient ICE state (a missed connectivity check) that
		// commonly self-heals; the ICE agent itself escalates it to "Failed" after
		// its failedTimeout if it doesn't recover. Only Failed/Closed are terminal.
		if state == webrtc.PeerConnectionStateFailed ||
			state == webrtc.PeerConnectionStateClosed {
			if h.cfg.OnDisconnect != nil {
				h.cfg.OnDisconnect()
			}
		}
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
func (h *HostPeer) Stats() *metrics.StatsTracker {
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
