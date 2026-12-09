package tunnel

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/pion/webrtc/v4"
	"github.com/GuilhermePSF/p2p/internal/logger"
)

// DefaultSTUNServers are reliable, open STUN servers across multiple global providers and ports for NAT hole punching.
var DefaultSTUNServers = []webrtc.ICEServer{
	{URLs: []string{"stun:stun.l.google.com:19302"}},
	{URLs: []string{"stun:stun1.l.google.com:19302"}},
	{URLs: []string{"stun:stun2.l.google.com:19302"}},
	{URLs: []string{"stun:stun3.l.google.com:19302"}},
	{URLs: []string{"stun:stun4.l.google.com:19302"}},
	{URLs: []string{"stun:stun.cloudflare.com:3478"}},
	{URLs: []string{"stun:stun.services.mozilla.com:3478"}},
	{URLs: []string{"stun:stun.nextcloud.com:443"}}, // Port 443 helps bypass restricted egress firewalls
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

// NewSession initializes a WebRTC session configured with STUN servers, UPnP port mapping, and low-latency ICE timeouts.
func NewSession(ctx context.Context, log *logger.Logger) (*Session, error) {
	if log == nil {
		log = logger.DefaultLogger
	}
	if ctx == nil {
		ctx = context.Background()
	}

	settingEngine := webrtc.SettingEngine{}
	settingEngine.SetICETimeouts(15*time.Second, 75*time.Second, 2*time.Second)
	settingEngine.SetSTUNGatherTimeout(3 * time.Second)
	settingEngine.SetIncludeLoopbackCandidate(true)
	settingEngine.SetInterfaceFilter(func(name string) bool {
		lower := strings.ToLower(name)
		if strings.HasPrefix(lower, "docker") ||
			strings.HasPrefix(lower, "br-") ||
			strings.HasPrefix(lower, "veth") ||
			strings.HasPrefix(lower, "virbr") ||
			strings.HasPrefix(lower, "tailscale") {
			return false
		}
		return true
	})

	subCtx, cancel := context.WithCancel(ctx)

	// Prepare ICE servers (default public STUN + optional TURN relay fallback)
	iceServers := append([]webrtc.ICEServer{}, DefaultSTUNServers...)
	if turnServer := os.Getenv("P2P_TURN_SERVER"); turnServer != "" {
		iceServers = append(iceServers, webrtc.ICEServer{
			URLs:       []string{turnServer},
			Username:   os.Getenv("P2P_TURN_USER"),
			Credential: os.Getenv("P2P_TURN_PASS"),
		})
	}

	api := webrtc.NewAPI(webrtc.WithSettingEngine(settingEngine))
	pc, err := api.NewPeerConnection(webrtc.Configuration{
		ICEServers: iceServers,
	})
	if err != nil {
		cancel()
		return nil, fmt.Errorf("create peer connection: %w", err)
	}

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

	// If signaling state is already stable, an answer has already been applied.
	// Ignore duplicate answer arrivals idempotently without error.
	if s.pc.SignalingState() == webrtc.SignalingStateStable {
		s.log.Info("Remote answer already applied (signaling state is stable).")
		return nil
	}

	remoteDesc := s.pc.RemoteDescription()
	if remoteDesc != nil && remoteDesc.SDP == answer.SDP {
		s.log.Info("Remote answer already applied.")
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

// ConnectionState returns the current WebRTC peer connection state.
func (s *Session) ConnectionState() webrtc.PeerConnectionState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.pc == nil {
		return webrtc.PeerConnectionStateClosed
	}
	return s.pc.ConnectionState()
}

// IsClosed returns whether the session has been closed.
func (s *Session) IsClosed() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.closed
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

	if s.pc != nil {
		return s.pc.Close()
	}
	return nil
}
