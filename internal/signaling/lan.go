package signaling

import (
	"context"
	"encoding/base64"
	"fmt"
	"net"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/GuilhermePSF/p2p/internal/logger"
	"github.com/GuilhermePSF/p2p/internal/protocol"
)

const (
	lanMulticastIP  = "239.255.77.88"
	lanDefaultPort  = 25550
	lanPrefixOffer  = "P2P_LAN_O:"
	lanPrefixQuery  = "P2P_LAN_Q:"
	lanPrefixAnswer = "P2P_LAN_A:"
)

func lanListenConfig() net.ListenConfig {
	return net.ListenConfig{
		Control: func(network, address string, c syscall.RawConn) error {
			var opErr error
			err := c.Control(func(fd uintptr) {
				_ = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_BROADCAST, 1)
				_ = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
			})
			if err != nil {
				return err
			}
			return opErr
		},
	}
}

// LanRendezvous provides ultra-fast (<10ms) zero-configuration peer signaling
// across local WiFi and LAN subnets, bypassing external firewalls and internet latency.
type LanRendezvous struct {
	log          *logger.Logger
	mu           sync.RWMutex
	offers       map[string][]byte // room -> packed offer payload
	answers      map[string][]byte // room -> packed answer payload
	offerChans   map[string]chan string
	answerChans  map[string]chan string
	offerPwd     map[string]string // room -> password expected while a QueryOffer wait is active
	answerPwd    map[string]string // room -> password expected while a WaitForAnswer wait is active
	listeners    []*net.UDPConn
	sendConn     *net.UDPConn
	broadcastIPs []net.IP
	port         int
	closed       bool
	stopCh       chan struct{}
}

// NewLanRendezvous initializes a LAN rendezvous service.
func NewLanRendezvous(l *logger.Logger) *LanRendezvous {
	if l == nil {
		l = logger.DefaultLogger
	}

	lr := &LanRendezvous{
		log:         l,
		offers:      make(map[string][]byte),
		answers:     make(map[string][]byte),
		offerChans:  make(map[string]chan string),
		answerChans: make(map[string]chan string),
		offerPwd:    make(map[string]string),
		answerPwd:   make(map[string]string),
		stopCh:      make(chan struct{}),
		port:        lanDefaultPort,
	}

	lr.broadcastIPs = lr.calculateBroadcastAddresses()
	lc := lanListenConfig()

	// 1. Create UDP sender socket with SO_BROADCAST and SO_REUSEADDR
	sendConn, err := lc.ListenPacket(context.Background(), "udp4", ":0")
	if err == nil {
		if udp, ok := sendConn.(*net.UDPConn); ok {
			lr.sendConn = udp
		}
	}

	// 2. Bind broadcast/unicast listener on lanDefaultPort (or fallback ports)
	for port := lanDefaultPort; port < lanDefaultPort+5; port++ {
		bConn, err := lc.ListenPacket(context.Background(), "udp4", fmt.Sprintf("0.0.0.0:%d", port))
		if err == nil {
			if udp, ok := bConn.(*net.UDPConn); ok {
				_ = udp.SetReadBuffer(128 * 1024)
				lr.listeners = append(lr.listeners, udp)
				lr.port = port
				go lr.listenLoop(udp)
				break
			}
		}
	}

	// 3. Try to bind multicast listener on the chosen port
	mAddr, err := net.ResolveUDPAddr("udp4", fmt.Sprintf("%s:%d", lanMulticastIP, lr.port))
	if err == nil {
		mConn, err := net.ListenMulticastUDP("udp4", nil, mAddr)
		if err == nil {
			_ = mConn.SetReadBuffer(128 * 1024)
			lr.listeners = append(lr.listeners, mConn)
			go lr.listenLoop(mConn)
		}
	}

	return lr
}

// calculateBroadcastAddresses discovers local network interface broadcast IPs,
// filtering out virtual bridges (Docker, Libvirt, VM adapters).
func (lr *LanRendezvous) calculateBroadcastAddresses() []net.IP {
	var ips []net.IP
	ifaces, err := net.Interfaces()
	if err != nil {
		return []net.IP{net.IPv4bcast}
	}

	for _, ifi := range ifaces {
		if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagLoopback != 0 {
			continue
		}
		// Skip virtual adapters and container bridges
		name := strings.ToLower(ifi.Name)
		if strings.HasPrefix(name, "docker") ||
			strings.HasPrefix(name, "virbr") ||
			strings.HasPrefix(name, "br-") ||
			strings.HasPrefix(name, "veth") {
			continue
		}

		addrs, err := ifi.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok || ipNet.IP.To4() == nil {
				continue
			}
			ip := ipNet.IP.To4()
			mask := ipNet.Mask
			if len(mask) == 4 {
				bcast := net.IPv4(
					ip[0]|^mask[0],
					ip[1]|^mask[1],
					ip[2]|^mask[2],
					ip[3]|^mask[3],
				)
				ips = append(ips, bcast)
			}
		}
	}

	if len(ips) == 0 {
		ips = append(ips, net.IPv4bcast)
	}
	return ips
}

func (lr *LanRendezvous) listenLoop(conn *net.UDPConn) {
	buf := make([]byte, 4096)
	for {
		select {
		case <-lr.stopCh:
			return
		default:
		}

		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		n, src, err := conn.ReadFromUDP(buf)
		if err != nil {
			continue
		}

		msg := string(buf[:n])

		// Handle Incoming Offer
		if strings.HasPrefix(msg, lanPrefixOffer) {
			rest := msg[len(lanPrefixOffer):]
			parts := strings.SplitN(rest, ":", 2)
			if len(parts) == 2 {
				room := parts[0]
				payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
				if err == nil && len(payloadBytes) > 0 {
					lr.handleIncomingOffer(room, payloadBytes)
				}
			}
		} else if strings.HasPrefix(msg, lanPrefixQuery) {
			// Handle Incoming Query for Room Offer
			room := strings.TrimSpace(msg[len(lanPrefixQuery):])
			lr.handleIncomingQuery(room, src)
		} else if strings.HasPrefix(msg, lanPrefixAnswer) {
			// Handle Incoming Answer
			rest := msg[len(lanPrefixAnswer):]
			parts := strings.SplitN(rest, ":", 2)
			if len(parts) == 2 {
				room := parts[0]
				payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
				if err == nil && len(payloadBytes) > 0 {
					lr.handleIncomingAnswer(room, payloadBytes)
				}
			}
		}
	}
}

func (lr *LanRendezvous) handleIncomingOffer(room string, payloadBytes []byte) {
	lr.mu.RLock()
	ch, waiting := lr.offerChans[room]
	password := lr.offerPwd[room]
	lr.mu.RUnlock()

	if waiting && ch != nil {
		if offer, err := UnpackDHTToken(room, password, payloadBytes); err == nil && strings.HasPrefix(offer, protocol.OfferPrefix) {
			select {
			case ch <- offer:
			default:
			}
		}
	}
}

func (lr *LanRendezvous) handleIncomingAnswer(room string, payloadBytes []byte) {
	lr.mu.RLock()
	ch, waiting := lr.answerChans[room]
	password := lr.answerPwd[room]
	lr.mu.RUnlock()

	if waiting && ch != nil {
		if answer, err := UnpackDHTToken(room, password, payloadBytes); err == nil && strings.HasPrefix(answer, protocol.AnswerPrefix) {
			select {
			case ch <- answer:
			default:
			}
		}
	}
}

func (lr *LanRendezvous) handleIncomingQuery(room string, src *net.UDPAddr) {
	lr.mu.RLock()
	payload, ok := lr.offers[room]
	lr.mu.RUnlock()

	if ok && len(payload) > 0 {
		packet := fmt.Sprintf("%s%s:%s", lanPrefixOffer, room, base64.RawURLEncoding.EncodeToString(payload))
		lr.sendDirect([]byte(packet), src)
	}
}

func (lr *LanRendezvous) sendBroadcast(data []byte) {
	lr.mu.RLock()
	conn := lr.sendConn
	lr.mu.RUnlock()

	if conn == nil {
		return
	}

	// 1. Multicast group
	mAddr := &net.UDPAddr{IP: net.ParseIP(lanMulticastIP), Port: lr.port}
	_, _ = conn.WriteToUDP(data, mAddr)

	// 2. Loopback local delivery
	loopAddr := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: lr.port}
	_, _ = conn.WriteToUDP(data, loopAddr)

	// 3. Subnet broadcast addresses
	for _, bcast := range lr.broadcastIPs {
		dst := &net.UDPAddr{IP: bcast, Port: lr.port}
		_, _ = conn.WriteToUDP(data, dst)
	}
}

func (lr *LanRendezvous) sendDirect(data []byte, dst *net.UDPAddr) {
	lr.mu.RLock()
	conn := lr.sendConn
	lr.mu.RUnlock()

	if conn != nil && dst != nil {
		_, _ = conn.WriteToUDP(data, dst)
	}
}

// BroadcastOffer registers the offer and broadcasts it across the local LAN subnet,
// with optional direct unicast to known peer IPs.
func (lr *LanRendezvous) BroadcastOffer(roomCode string, payload []byte, peerIP ...string) {
	lr.mu.Lock()
	lr.offers[roomCode] = payload
	lr.mu.Unlock()

	packet := fmt.Sprintf("%s%s:%s", lanPrefixOffer, roomCode, base64.RawURLEncoding.EncodeToString(payload))
	data := []byte(packet)

	for _, ipStr := range peerIP {
		ipStr = strings.TrimSpace(ipStr)
		if ipStr != "" {
			if addr, err := net.ResolveUDPAddr("udp4", fmt.Sprintf("%s:%d", ipStr, lr.port)); err == nil {
				lr.sendDirect(data, addr)
			}
		}
	}

	lr.sendBroadcast(data)
}

// BroadcastAnswer sends the answer across the local LAN subnet,
// with optional direct unicast to known peer IPs.
func (lr *LanRendezvous) BroadcastAnswer(roomCode string, payload []byte, peerIP ...string) {
	lr.mu.Lock()
	lr.answers[roomCode] = payload
	lr.mu.Unlock()

	packet := fmt.Sprintf("%s%s:%s", lanPrefixAnswer, roomCode, base64.RawURLEncoding.EncodeToString(payload))
	data := []byte(packet)

	for _, ipStr := range peerIP {
		ipStr = strings.TrimSpace(ipStr)
		if ipStr != "" {
			if addr, err := net.ResolveUDPAddr("udp4", fmt.Sprintf("%s:%d", ipStr, lr.port)); err == nil {
				lr.sendDirect(data, addr)
			}
		}
	}

	lr.sendBroadcast(data)
}

// QueryOffer broadcasts a request for the room's offer on LAN, with optional direct unicast
// to peerIP (which bypasses router multicast filters completely), and returns a channel receiving the answer.
func (lr *LanRendezvous) QueryOffer(ctx context.Context, roomCode, password string, peerIP ...string) <-chan string {
	resChan := make(chan string, 1)

	lr.mu.Lock()
	lr.offerChans[roomCode] = resChan
	lr.offerPwd[roomCode] = password
	lr.mu.Unlock()

	packet := []byte(fmt.Sprintf("%s%s", lanPrefixQuery, roomCode))

	var directAddrs []*net.UDPAddr
	for _, ipStr := range peerIP {
		ipStr = strings.TrimSpace(ipStr)
		if ipStr != "" {
			if addr, err := net.ResolveUDPAddr("udp4", fmt.Sprintf("%s:%d", ipStr, lr.port)); err == nil {
				directAddrs = append(directAddrs, addr)
			}
		}
	}

	go func() {
		defer func() {
			lr.mu.Lock()
			delete(lr.offerChans, roomCode)
			delete(lr.offerPwd, roomCode)
			lr.mu.Unlock()
		}()

		// Send initial query and repeat every 500ms
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()

		for _, dAddr := range directAddrs {
			lr.sendDirect(packet, dAddr)
		}
		lr.sendBroadcast(packet)

		for {
			select {
			case <-ctx.Done():
				return
			case <-lr.stopCh:
				return
			case <-ticker.C:
				for _, dAddr := range directAddrs {
					lr.sendDirect(packet, dAddr)
				}
				lr.sendBroadcast(packet)
			}
		}
	}()

	return resChan
}

// WaitForAnswer waits for an answer to be received over LAN.
func (lr *LanRendezvous) WaitForAnswer(ctx context.Context, roomCode, password string) <-chan string {
	resChan := make(chan string, 1)

	lr.mu.Lock()
	lr.answerChans[roomCode] = resChan
	lr.answerPwd[roomCode] = password
	lr.mu.Unlock()

	go func() {
		select {
		case <-ctx.Done():
		case <-lr.stopCh:
		}
		lr.mu.Lock()
		delete(lr.answerChans, roomCode)
		delete(lr.answerPwd, roomCode)
		lr.mu.Unlock()
	}()

	return resChan
}

// Close terminates LAN rendezvous listeners and sockets.
func (lr *LanRendezvous) Close() {
	lr.mu.Lock()
	defer lr.mu.Unlock()

	if lr.closed {
		return
	}
	lr.closed = true
	close(lr.stopCh)

	for _, conn := range lr.listeners {
		_ = conn.Close()
	}
	lr.listeners = nil

	if lr.sendConn != nil {
		_ = lr.sendConn.Close()
		lr.sendConn = nil
	}
}
