package p2p

import (
	"context"
	"fmt"
	"net"
	"sync"
	"sync/atomic"

	"github.com/pion/webrtc/v4"
	"playp2p/internal/logger"
)

// ClientConfig defines parameters for joining a game room.
type ClientConfig struct {
	LocalPort  int
	OfferToken string
	Logger     *logger.Logger
}

// ClientPeer manages the player-side P2P WebRTC session and local TCP loopback listener.
type ClientPeer struct {
	cfg         ClientConfig
	session     *Session
	stats       *StatsTracker
	codec       *TokenCodec
	log         *logger.Logger
	answerToken string
	listener    net.Listener
	streamSeq   atomic.Uint64
	mu          sync.RWMutex
}

// NewClientPeer instantiates a new ClientPeer.
func NewClientPeer(cfg ClientConfig) *ClientPeer {
	l := cfg.Logger
	if l == nil {
		l = logger.DefaultLogger
	}
	return &ClientPeer{
		cfg:   cfg,
		stats: NewStatsTracker(),
		codec: NewTokenCodec(),
		log:   l,
	}
}

// Init decodes the Host offer, starts the WebRTC session, binds the local loopback TCP port, and returns the Answer token.
func (c *ClientPeer) Init(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	offer, err := c.codec.Decode(c.cfg.OfferToken)
	if err != nil {
		return "", fmt.Errorf("decode offer token: %w", err)
	}

	session, err := NewSession(ctx, c.log)
	if err != nil {
		return "", fmt.Errorf("init session: %w", err)
	}
	c.session = session

	c.setupControlChannel(session)
	c.setupStateMonitoring(session)

	answer, err := session.ApplyRemoteOffer(*offer)
	if err != nil {
		_ = session.Close()
		return "", fmt.Errorf("apply offer: %w", err)
	}

	token, err := c.codec.Encode(*answer)
	if err != nil {
		_ = session.Close()
		return "", fmt.Errorf("encode answer: %w", err)
	}
	c.answerToken = token

	if err := c.startLoopbackListener(); err != nil {
		_ = session.Close()
		return "", err
	}

	return token, nil
}

// setupControlChannel listens for the host's ping channel to echo heartbeats.
func (c *ClientPeer) setupControlChannel(session *Session) {
	session.OnDataChannel(func(dc *webrtc.DataChannel) {
		if dc.Label() == "control" {
			c.log.P2P("Host control channel established.")
			go StartHeartbeat(session.Context(), dc, c.stats)
		}
	})
}

// setupStateMonitoring tracks connection state changes.
func (c *ClientPeer) setupStateMonitoring(session *Session) {
	session.OnStateChange(func(state webrtc.PeerConnectionState) {
		c.log.P2P("P2P Connection State: %s", state.String())
		c.stats.SetStatus(state.String())
		if state == webrtc.PeerConnectionStateFailed {
			c.log.Warn("P2P hole punching failed. Check firewall or router NAT settings.")
		}
	})
}

// startLoopbackListener opens the local TCP port that the local game client connects to.
// If the preferred port is occupied, it attempts subsequent fallback ports.
func (c *ClientPeer) startLoopbackListener() error {
	preferredPort := c.cfg.LocalPort
	var ln net.Listener
	var err error

	for port := preferredPort; port < preferredPort+10; port++ {
		addr := fmt.Sprintf("127.0.0.1:%d", port)
		ln, err = net.Listen("tcp", addr)
		if err == nil {
			if port != preferredPort {
				c.log.Warn("Preferred local port %d was occupied, bound to fallback port %d", preferredPort, port)
			}
			c.cfg.LocalPort = port
			break
		}
	}

	if ln == nil {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return fmt.Errorf("bind local loopback: %w", err)
		}
		c.cfg.LocalPort = ln.Addr().(*net.TCPAddr).Port
		c.log.Warn("Bound to dynamic local port %d", c.cfg.LocalPort)
	}

	c.listener = ln
	c.log.Info("Local loopback listener ready on 127.0.0.1:%d", c.cfg.LocalPort)
	c.log.Info("Point your game client to 127.0.0.1:%d", c.cfg.LocalPort)

	go c.acceptLoop(ln)
	return nil
}

// acceptLoop accepts incoming local TCP game client connections.
func (c *ClientPeer) acceptLoop(ln net.Listener) {
	for {
		tcpConn, err := ln.Accept()
		if err != nil {
			c.mu.RLock()
			ctx := c.session.Context()
			c.mu.RUnlock()
			select {
			case <-ctx.Done():
				return
			default:
				continue
			}
		}
		go c.handleGameConnection(tcpConn)
	}
}

// handleGameConnection opens a dedicated WebRTC DataChannel for each accepted game socket.
func (c *ClientPeer) handleGameConnection(tcpConn net.Conn) {
	c.stats.ConnOpened()
	seq := c.streamSeq.Add(1)
	channelName := fmt.Sprintf("stream-%d", seq)
	c.log.Conn("Local game client connected. Creating P2P data channel: %s", channelName)

	c.mu.RLock()
	session := c.session
	c.mu.RUnlock()

	if session == nil {
		_ = tcpConn.Close()
		c.stats.ConnClosed()
		return
	}

	dc, err := session.CreateDataChannel(channelName)
	if err != nil {
		c.log.Error("Failed to create data channel %s: %v", channelName, err)
		_ = tcpConn.Close()
		c.stats.ConnClosed()
		return
	}

	dc.OnOpen(func() {
		c.log.Info("P2P DataChannel %s open! Streaming game traffic...", channelName)
		defer c.stats.ConnClosed()
		PipeDataChannel(session.Context(), tcpConn, dc, c.stats, true)
	})
}

// Stats returns the active statistics tracker.
func (c *ClientPeer) Stats() *StatsTracker {
	return c.stats
}

// BoundPort returns the actual local loopback TCP port bound by the listener.
func (c *ClientPeer) BoundPort() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.cfg.LocalPort
}

// AnswerToken returns the generated answer token.
func (c *ClientPeer) AnswerToken() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.answerToken
}

// Close gracefully terminates the listener and WebRTC session.
func (c *ClientPeer) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.listener != nil {
		_ = c.listener.Close()
	}
	if c.session != nil {
		return c.session.Close()
	}
	return nil
}
