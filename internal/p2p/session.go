package p2p

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/pion/webrtc/v4"
	"playp2p/internal/logger"
)

// DefaultSTUNServers are reliable, open STUN servers for NAT hole punching.
var DefaultSTUNServers = []webrtc.ICEServer{
	{URLs: []string{"stun:stun.l.google.com:19302"}},
	{URLs: []string{"stun:stun1.l.google.com:19302"}},
	{URLs: []string{"stun:stun2.l.google.com:19302"}},
	{URLs: []string{"stun:stun.cloudflare.com:3478"}},
}

// Session wraps a Pion WebRTC PeerConnection with clean, high-level lifecycle abstractions.
type Session struct {
	pc     *webrtc.PeerConnection
	log    *logger.Logger
	ctx    context.Context
	cancel context.CancelFunc
	mu     sync.RWMutex
	closed bool
}

// NewSession initializes a WebRTC session configured with STUN servers and low-latency ICE timeouts.
func NewSession(ctx context.Context, log *logger.Logger) (*Session, error) {
	if log == nil {
		log = logger.DefaultLogger
	}

	settingEngine := webrtc.SettingEngine{}
	settingEngine.SetICETimeouts(10*time.Second, 30*time.Second, 2*time.Second)
	settingEngine.SetInterfaceFilter(func(name string) bool {
		lower := strings.ToLower(name)
		if strings.HasPrefix(lower, "docker") ||
			strings.HasPrefix(lower, "br-") ||
			strings.HasPrefix(lower, "veth") ||
			strings.HasPrefix(lower, "virbr") {
			return false
		}
		return true
	})

	api := webrtc.NewAPI(webrtc.WithSettingEngine(settingEngine))
	pc, err := api.NewPeerConnection(webrtc.Configuration{
		ICEServers: DefaultSTUNServers,
	})
	if err != nil {
		return nil, fmt.Errorf("create peer connection: %w", err)
	}

	subCtx, cancel := context.WithCancel(context.Background())
	return &Session{
		pc:     pc,
		log:    log,
		ctx:    subCtx,
		cancel: cancel,
	}, nil
}

// CreateOffer creates an SDP offer, sets it as local description, and gathers all ICE candidates.
func (s *Session) CreateOffer() (*webrtc.SessionDescription, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return nil, ErrPeerClosed
	}

	offer, err := s.pc.CreateOffer(nil)
	if err != nil {
		return nil, fmt.Errorf("create offer: %w", err)
	}

	gatherComplete := webrtc.GatheringCompletePromise(s.pc)
	if err := s.pc.SetLocalDescription(offer); err != nil {
		return nil, fmt.Errorf("set local description: %w", err)
	}

	s.log.Info("Gathering STUN & local ICE candidates...")
	select {
	case <-gatherComplete:
		s.log.Info("ICE candidate gathering complete.")
	case <-time.After(8 * time.Second):
		s.log.Warn("ICE gathering timed out, proceeding with collected candidates.")
	}

	return s.pc.LocalDescription(), nil
}

// ApplyRemoteOffer applies an incoming host offer, creates an answer, and gathers ICE candidates.
func (s *Session) ApplyRemoteOffer(offer webrtc.SessionDescription) (*webrtc.SessionDescription, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return nil, ErrPeerClosed
	}

	if err := s.pc.SetRemoteDescription(offer); err != nil {
		return nil, fmt.Errorf("set remote description: %w", err)
	}

	answer, err := s.pc.CreateAnswer(nil)
	if err != nil {
		return nil, fmt.Errorf("create answer: %w", err)
	}

	gatherComplete := webrtc.GatheringCompletePromise(s.pc)
	if err := s.pc.SetLocalDescription(answer); err != nil {
		return nil, fmt.Errorf("set local answer: %w", err)
	}

	s.log.Info("Gathering STUN & local ICE candidates...")
	select {
	case <-gatherComplete:
		s.log.Info("ICE candidate gathering complete.")
	case <-time.After(8 * time.Second):
		s.log.Warn("ICE gathering timed out, proceeding with collected candidates.")
	}

	return s.pc.LocalDescription(), nil
}

// ApplyRemoteAnswer applies the remote answer to complete the P2P connection handshake.
func (s *Session) ApplyRemoteAnswer(answer webrtc.SessionDescription) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return ErrPeerClosed
	}

	if s.pc.RemoteDescription() != nil {
		s.log.Info("Remote answer already applied. Hole punching in progress...")
		return nil
	}

	if err := s.pc.SetRemoteDescription(answer); err != nil {
		return fmt.Errorf("set remote answer: %w", err)
	}

	s.log.Info("Remote answer applied. Hole punching P2P connection...")
	return nil
}

// CreateDataChannel creates a new WebRTC DataChannel on this session.
func (s *Session) CreateDataChannel(label string) (*webrtc.DataChannel, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.closed {
		return nil, ErrPeerClosed
	}
	return s.pc.CreateDataChannel(label, nil)
}

// OnDataChannel registers a callback for incoming DataChannels created by the remote peer.
func (s *Session) OnDataChannel(fn func(*webrtc.DataChannel)) {
	s.pc.OnDataChannel(fn)
}

// OnStateChange registers a callback triggered when connection state transitions.
func (s *Session) OnStateChange(fn func(webrtc.PeerConnectionState)) {
	s.pc.OnConnectionStateChange(fn)
}

// Context returns the session lifecycle context.
func (s *Session) Context() context.Context {
	return s.ctx
}

// Close closes the underlying peer connection and cancels the session context.
func (s *Session) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return nil
	}
	s.closed = true
	s.cancel()
	return s.pc.Close()
}
