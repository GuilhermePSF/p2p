package tunnel

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/GuilhermePSF/p2p/internal/logger"
	"github.com/GuilhermePSF/p2p/internal/nat"
	"github.com/pion/ice/v4"
	"github.com/pion/webrtc/v4"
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

// Session wraps a Pion WebRTC PeerConnection with a unified ICE UDP mux and UPnP port mapping.
type Session struct {
	pc        *webrtc.PeerConnection
	udpMux    ice.UDPMux
	mapper    *nat.PortMapper
	upnpDone  chan struct{}
	boundPort int
	log       *logger.Logger
	ctx       context.Context
	cancel    context.CancelFunc
	mu        sync.RWMutex
	closed    bool
}

// NewSession initializes a WebRTC session configured with STUN servers, a single bound
// UDP mux port, background UPnP IGD port forwarding for that exact port, and low-latency ICE timeouts.
func NewSession(ctx context.Context, log *logger.Logger) (*Session, error) {
	if log == nil {
		log = logger.DefaultLogger
	}
	subCtx, cancel := context.WithCancel(ctx)

	lc := &net.ListenConfig{}
	packetConn, err := lc.ListenPacket(subCtx, "udp", ":0")
	if err != nil {
		cancel()
		return nil, fmt.Errorf("listen ice udp socket: %w", err)
	}
	udpConn, ok := packetConn.(*net.UDPConn)
	if !ok {
		if cerr := packetConn.Close(); cerr != nil {
			log.Debug("Closing unexpected packet conn: %v", cerr)
		}
		cancel()
		return nil, fmt.Errorf("unexpected ICE socket type %T", packetConn)
	}
	udpMux := webrtc.NewICEUDPMux(nil, udpConn)

	settingEngine := webrtc.SettingEngine{}
	settingEngine.SetICEUDPMux(udpMux)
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
		if cerr := udpMux.Close(); cerr != nil {
			log.Debug("Closing ICE UDP mux after error: %v", cerr)
		}
		cancel()
		return nil, fmt.Errorf("create peer connection: %w", err)
	}

	var boundPort int
	if addr, ok := udpConn.LocalAddr().(*net.UDPAddr); ok {
		boundPort = addr.Port
	}
	mapper := nat.NewPortMapper(log)
	upnpDone := make(chan struct{})
	go func() {
		defer close(upnpDone)
		if boundPort <= 0 {
			return
		}
		if err := mapper.ForwardPort(subCtx, boundPort); err != nil {
			log.Debug("UPnP port forwarding error on port %d: %v", boundPort, err)
		}
	}()

	return &Session{
		pc:        pc,
		udpMux:    udpMux,
		mapper:    mapper,
		upnpDone:  upnpDone,
		boundPort: boundPort,
		log:       log,
		ctx:       subCtx,
		cancel:    cancel,
	}, nil
}

const iceGatherTimeout = 8 * time.Second

// setLocalAndGather sets desc as the local SDP and waits for ICE candidate gathering (up to iceGatherTimeout).
func (s *Session) setLocalAndGather(desc webrtc.SessionDescription, label string) (*webrtc.SessionDescription, error) {
	gatherComplete := webrtc.GatheringCompletePromise(s.pc)
	if err := s.pc.SetLocalDescription(desc); err != nil {
		return nil, fmt.Errorf("set local %s: %w", label, err)
	}

	s.log.Info("Gathering STUN & local ICE candidates...")
	select {
	case <-gatherComplete:
		s.log.Info("ICE candidate gathering complete.")
	case <-time.After(iceGatherTimeout):
		s.log.Warn("ICE gathering timed out, proceeding with collected candidates.")
	}

	// Ensure parallel UPnP mapping finished before finalizing candidates (adds 0s when STUN took >=2s).
	if s.upnpDone != nil {
		select {
		case <-s.upnpDone:
		case <-time.After(1500 * time.Millisecond):
		}
	}

	local := s.pc.LocalDescription()
	if local != nil {
		if extIP := s.mapper.ExternalIP(); extIP != "" && s.boundPort > 0 {
			updated := prependUPnPCandidate(local.SDP, extIP, s.boundPort)
			if updated != local.SDP {
				s.log.Info("UPnP: Advertised mapped candidate %s:%d", extIP, s.boundPort)
				local = &webrtc.SessionDescription{Type: local.Type, SDP: updated}
			}
		}
		s.log.Debug("Local ICE candidates: %s", summarizeCandidates(local.SDP))
	}
	return local, nil
}

// prependUPnPCandidate puts the verified UPnP-mapped external UDP endpoint first so CompactSDP
// keeps it and ICE checks it immediately (even when the remote peer is behind symmetric CGNAT).
func prependUPnPCandidate(sdp, extIP string, port int) string {
	parsed := net.ParseIP(strings.TrimSpace(extIP))
	if parsed == nil || parsed.IsUnspecified() || parsed.IsLoopback() || port <= 0 || port > 65535 {
		return sdp
	}
	ipStr := parsed.String()
	raddr := "0.0.0.0"
	if parsed.To4() == nil {
		raddr = "::"
	}
	target := fmt.Sprintf(" %s %d typ ", ipStr, port)
	cand := fmt.Sprintf("a=candidate:upnp 1 udp 1694498815 %s %d typ srflx raddr %s rport 0", ipStr, port, raddr)
	sep := "\r\n"
	if !strings.Contains(sdp, "\r\n") {
		sep = "\n"
	}
	lines := strings.Split(sdp, sep)
	for i, line := range lines {
		if !strings.HasPrefix(line, "a=candidate:") {
			continue
		}
		if strings.Contains(line, target) {
			return sdp
		}
		out := make([]string, 0, len(lines)+1)
		out = append(out, lines[:i]...)
		out = append(out, cand)
		out = append(out, lines[i:]...)
		return strings.Join(out, sep)
	}
	return sdp
}

func summarizeCandidates(sdp string) string {
	var host, srflx, relay, v4, v6 int
	var srflxList []string
	for _, line := range strings.Split(sdp, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "a=candidate:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 8 {
			continue
		}
		switch fields[7] {
		case "host":
			host++
		case "srflx":
			srflx++
			if len(srflxList) < 6 {
				srflxList = append(srflxList, fmt.Sprintf("%s:%s", fields[4], fields[5]))
			}
		case "relay":
			relay++
		}
		if strings.Contains(fields[4], ":") {
			v6++
		} else {
			v4++
		}
	}
	summary := fmt.Sprintf("host=%d srflx=%d relay=%d (ipv4=%d ipv6=%d)", host, srflx, relay, v4, v6)
	if len(srflxList) > 0 {
		summary += " srflx=[" + strings.Join(srflxList, ", ") + "]"
	}
	return summary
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

	return s.setLocalAndGather(offer, "description")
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
	s.log.Debug("Remote offer ICE candidates: %s", summarizeCandidates(offer.SDP))

	answer, err := s.pc.CreateAnswer(nil)
	if err != nil {
		return nil, fmt.Errorf("create answer: %w", err)
	}

	return s.setLocalAndGather(answer, "answer")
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
	s.log.Debug("Remote answer ICE candidates: %s", summarizeCandidates(answer.SDP))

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

// Close closes the underlying peer connection, releases the UPnP mapping, and closes the ICE UDP mux.
func (s *Session) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	s.cancel()
	pc, mux, mapper, upnpDone := s.pc, s.udpMux, s.mapper, s.upnpDone
	s.mu.Unlock()

	var firstErr error
	if pc != nil {
		if err := pc.Close(); err != nil {
			firstErr = err
		}
	}
	if upnpDone != nil {
		<-upnpDone
	}
	if mapper != nil {
		mapper.Close()
	}
	if mux != nil {
		if err := mux.Close(); err != nil && !errors.Is(err, net.ErrClosed) && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
