package p2p

import (
	"context"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/webrtc/v4"
	"playp2p/internal/logger"
)

type ClientConfig struct {
	LocalPort  int
	OfferToken string
	Logger     *logger.Logger
}

type ClientPeer struct {
	cfg         ClientConfig
	pc          *webrtc.PeerConnection
	stats       *StatsTracker
	log         *logger.Logger
	ctx         context.Context
	cancel      context.CancelFunc
	answerToken string
	listener    net.Listener
	streamSeq   atomic.Uint64
	mu          sync.RWMutex
}

func NewClientPeer(cfg ClientConfig) *ClientPeer {
	l := cfg.Logger
	if l == nil {
		l = logger.DefaultLogger
	}
	return &ClientPeer{
		cfg:   cfg,
		stats: NewStatsTracker(),
		log:   l,
	}
}

// Init decodes the Host's offer, creates the WebRTC Answer, gathers candidates, and starts the TCP listener.
func (c *ClientPeer) Init(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.ctx, c.cancel = context.WithCancel(ctx)

	offer, err := DecodeSession(c.cfg.OfferToken)
	if err != nil {
		return "", fmt.Errorf("decode offer token: %w", err)
	}

	pc, err := NewPeerConnection(EngineConfig{Logger: c.log})
	if err != nil {
		return "", fmt.Errorf("create peer connection: %w", err)
	}
	c.pc = pc

	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		c.log.P2P("P2P Connection State: %s", state.String())
		c.stats.SetStatus(state.String())
	})

	// Listen for host's control channel to measure RTT
	pc.OnDataChannel(func(dc *webrtc.DataChannel) {
		if dc.Label() == "control" {
			c.log.P2P("Host control channel established.")
			go MeasurePing(c.ctx, dc, c.stats)
		}
	})

	if err := pc.SetRemoteDescription(*offer); err != nil {
		_ = pc.Close()
		return "", fmt.Errorf("set remote description: %w", err)
	}

	answer, err := pc.CreateAnswer(nil)
	if err != nil {
		_ = pc.Close()
		return "", fmt.Errorf("create answer: %w", err)
	}

	gatherComplete := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(answer); err != nil {
		_ = pc.Close()
		return "", fmt.Errorf("set local description: %w", err)
	}

	c.log.Info("Gathering STUN & local ICE candidates...")
	select {
	case <-gatherComplete:
		c.log.Info("ICE candidate gathering complete.")
	case <-time.After(5 * time.Second):
		c.log.Warn("ICE gathering timed out, proceeding with collected candidates.")
	}

	token, err := EncodeSession(*pc.LocalDescription())
	if err != nil {
		_ = pc.Close()
		return "", fmt.Errorf("encode session: %w", err)
	}
	c.answerToken = token

	// Start local TCP loopback listener
	listenAddr := fmt.Sprintf("127.0.0.1:%d", c.cfg.LocalPort)
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		_ = pc.Close()
		return "", fmt.Errorf("bind local loopback %s: %w", listenAddr, err)
	}
	c.listener = ln

	c.log.Info("Local loopback listener ready on %s", listenAddr)
	c.log.Info("Point your game client to %s", listenAddr)

	go c.acceptLoop(ln)

	return token, nil
}

func (c *ClientPeer) acceptLoop(ln net.Listener) {
	for {
		tcpConn, err := ln.Accept()
		if err != nil {
			c.mu.RLock()
			select {
			case <-c.ctx.Done():
				c.mu.RUnlock()
				return
			default:
			}
			c.mu.RUnlock()
			continue
		}

		go c.handleGameConnection(tcpConn)
	}
}

func (c *ClientPeer) handleGameConnection(tcpConn net.Conn) {
	c.stats.ConnOpened()
	seq := c.streamSeq.Add(1)
	channelName := fmt.Sprintf("stream-%d", seq)
	c.log.Conn("Local game client connected. Creating P2P data channel: %s", channelName)

	c.mu.RLock()
	pc := c.pc
	c.mu.RUnlock()

	if pc == nil || pc.ConnectionState() == webrtc.PeerConnectionStateClosed {
		_ = tcpConn.Close()
		c.stats.ConnClosed()
		return
	}

	dc, err := pc.CreateDataChannel(channelName, nil)
	if err != nil {
		c.log.Error("Failed to create data channel %s: %v", channelName, err)
		_ = tcpConn.Close()
		c.stats.ConnClosed()
		return
	}

	dc.OnOpen(func() {
		c.log.Info("P2P DataChannel %s open! Streaming game traffic...", channelName)
		defer c.stats.ConnClosed()
		PipeDataChannel(c.ctx, tcpConn, dc, c.stats, true)
	})
}

func (c *ClientPeer) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.cancel != nil {
		c.cancel()
	}
	if c.listener != nil {
		_ = c.listener.Close()
	}
	if c.pc != nil {
		return c.pc.Close()
	}
	return nil
}

func (c *ClientPeer) Stats() *StatsTracker {
	return c.stats
}

func (c *ClientPeer) AnswerToken() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.answerToken
}
