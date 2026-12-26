package signaling

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/GuilhermePSF/p2p/internal/logger"
)

const (
	lanMulticastIP   = "239.255.77.88"
	lanBasePort      = 25550
	lanPortRange     = 5
	lanMulticastPort = lanBasePort + lanPortRange
	maxLanTokenAge   = 2 * time.Minute
	lanPrefixOffer   = "P2P_LAN_O:"
	lanPrefixQuery   = "P2P_LAN_Q:"
	lanPrefixAnswer  = "P2P_LAN_A:"
)

type lanWaiter struct {
	role     role
	room     string
	password string
	ch       chan string
}

// LanRendezvous provides zero-configuration peer discovery across local Wi-Fi/LAN
// subnets and same-machine processes via UDP multicast, subnet broadcast, loopback,
// and optional direct unicast to --peer IPs.
type LanRendezvous struct {
	log          *logger.Logger
	mu           sync.RWMutex
	offers       map[string][]byte // room -> sealed offer payload (for query replies)
	waiters      map[string]lanWaiter
	listeners    []*net.UDPConn
	sendConn     *net.UDPConn
	broadcastIPs []net.IP
	closed       bool
	stopCh       chan struct{}
}

func lanListenConfig(log *logger.Logger) net.ListenConfig {
	return net.ListenConfig{
		Control: func(_, _ string, c syscall.RawConn) error {
			var sockErr error
			if err := c.Control(func(fd uintptr) {
				sockErr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_BROADCAST, 1)
			}); err != nil {
				return err
			}
			if sockErr != nil {
				log.Debug("LAN: SO_BROADCAST failed: %v", sockErr)
			}
			return nil
		},
	}
}

// NewLanRendezvous initializes LAN UDP listeners and sender sockets.
func NewLanRendezvous(l *logger.Logger) *LanRendezvous {
	if l == nil {
		l = logger.DefaultLogger
	}
	lr := &LanRendezvous{
		log:          l,
		offers:       make(map[string][]byte),
		waiters:      make(map[string]lanWaiter),
		stopCh:       make(chan struct{}),
		broadcastIPs: discoverBroadcastIPs(),
	}

	lc := lanListenConfig(l)
	if conn, err := lc.ListenPacket(context.Background(), "udp4", ":0"); err == nil {
		if udp, ok := conn.(*net.UDPConn); ok {
			lr.sendConn = udp
		}
	} else {
		l.Warn("LAN: Failed to open sender socket: %v", err)
	}

	// Bind first available exclusive port in [lanBasePort, lanBasePort+lanPortRange).
	// Sends fan out across the entire range so multiple processes on the same PC always hear each other.
	for port := lanBasePort; port < lanBasePort+lanPortRange; port++ {
		conn, err := lc.ListenPacket(context.Background(), "udp4", fmt.Sprintf("0.0.0.0:%d", port))
		if err == nil {
			if udp, ok := conn.(*net.UDPConn); ok {
				if rerr := udp.SetReadBuffer(128 * 1024); rerr != nil {
					l.Debug("LAN: SetReadBuffer on :%d failed: %v", port, rerr)
				}
				lr.listeners = append(lr.listeners, udp)
				go lr.listenLoop(udp)
				break
			}
		}
	}

	// Keep multicast on its own port so it never collides with the exclusive unicast/broadcast bind above.
	if mAddr, err := net.ResolveUDPAddr("udp4", fmt.Sprintf("%s:%d", lanMulticastIP, lanMulticastPort)); err == nil {
		if mConn, err := net.ListenMulticastUDP("udp4", nil, mAddr); err == nil {
			if rerr := mConn.SetReadBuffer(128 * 1024); rerr != nil {
				l.Debug("LAN: Multicast SetReadBuffer failed: %v", rerr)
			}
			lr.listeners = append(lr.listeners, mConn)
			go lr.listenLoop(mConn)
		} else {
			l.Debug("LAN: Multicast listener unavailable on %s: %v", mAddr, err)
		}
	} else {
		l.Debug("LAN: Resolve multicast address failed: %v", err)
	}

	return lr
}

func discoverBroadcastIPs() []net.IP {
	ifaces, err := net.Interfaces()
	if err != nil {
		return []net.IP{net.IPv4bcast}
	}
	var ips []net.IP
	for _, ifi := range ifaces {
		if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagLoopback != 0 {
			continue
		}
		name := strings.ToLower(ifi.Name)
		if strings.HasPrefix(name, "docker") || strings.HasPrefix(name, "virbr") ||
			strings.HasPrefix(name, "br-") || strings.HasPrefix(name, "veth") {
			continue
		}
		addrs, err := ifi.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok || ipNet.IP.To4() == nil || len(ipNet.Mask) != 4 {
				continue
			}
			ip, mask := ipNet.IP.To4(), ipNet.Mask
			ips = append(ips, net.IPv4(ip[0]|^mask[0], ip[1]|^mask[1], ip[2]|^mask[2], ip[3]|^mask[3]))
		}
	}
	if len(ips) == 0 {
		return []net.IP{net.IPv4bcast}
	}
	return ips
}

func (lr *LanRendezvous) name() string { return "LAN" }

func (lr *LanRendezvous) clearOffer(room string) {
	lr.mu.Lock()
	delete(lr.offers, room)
	lr.mu.Unlock()
}

func (lr *LanRendezvous) publish(ctx context.Context, r role, room, password, token string, peerIPs []string) error {
	sealRoom := roleKey(room, r)
	payload, err := SealToken(sealRoom, password, token, time.Now())
	if err != nil {
		return err
	}
	if r.name == roleOffer.name {
		lr.mu.Lock()
		lr.offers[room] = payload
		lr.mu.Unlock()
	}

	prefix := lanPrefixOffer
	if r.name == roleAnswer.name {
		prefix = lanPrefixAnswer
	}
	packet := []byte(fmt.Sprintf("%s%s:%s", prefix, room, base64.RawURLEncoding.EncodeToString(payload)))
	lr.sendPacket(packet, peerIPs)

	go runBackoff(ctx, []time.Duration{1 * time.Second, 2 * time.Second, 4 * time.Second, 7 * time.Second, 10 * time.Second}, func() {
		if fresh, err := SealToken(sealRoom, password, token, time.Now()); err == nil {
			if r.name == roleOffer.name {
				lr.mu.Lock()
				lr.offers[room] = fresh
				lr.mu.Unlock()
			}
			p := []byte(fmt.Sprintf("%s%s:%s", prefix, room, base64.RawURLEncoding.EncodeToString(fresh)))
			lr.sendPacket(p, peerIPs)
		}
	})
	return nil
}

func (lr *LanRendezvous) await(ctx context.Context, r role, room, password string, peerIPs []string) (string, error) {
	key := r.name + ":" + room
	ch := make(chan string, 1)

	lr.mu.Lock()
	lr.waiters[key] = lanWaiter{role: r, room: room, password: password, ch: ch}
	lr.mu.Unlock()
	defer func() {
		lr.mu.Lock()
		delete(lr.waiters, key)
		lr.mu.Unlock()
	}()

	if r.name == roleOffer.name {
		query := []byte(lanPrefixQuery + room)
		go func() {
			lr.sendPacket(query, peerIPs)
			ticker := time.NewTicker(500 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-lr.stopCh:
					return
				case <-ticker.C:
					lr.sendPacket(query, peerIPs)
				}
			}
		}()
	}

	select {
	case token := <-ch:
		return token, nil
	case <-ctx.Done():
		return "", ctx.Err()
	case <-lr.stopCh:
		return "", ErrOfferNotFound
	}
}

func (lr *LanRendezvous) listenLoop(conn *net.UDPConn) {
	buf := make([]byte, 4096)
	for {
		select {
		case <-lr.stopCh:
			return
		default:
		}
		if err := conn.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
			lr.log.Debug("LAN: SetReadDeadline failed: %v", err)
			return
		}
		n, src, err := conn.ReadFromUDP(buf)
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}
			if errors.Is(err, net.ErrClosed) {
				return
			}
			lr.log.Debug("LAN: Fatal read error on %v: %v", conn.LocalAddr(), err)
			return
		}
		msg := string(buf[:n])
		switch {
		case strings.HasPrefix(msg, lanPrefixOffer):
			lr.handlePayload(roleOffer, msg[len(lanPrefixOffer):])
		case strings.HasPrefix(msg, lanPrefixAnswer):
			lr.handlePayload(roleAnswer, msg[len(lanPrefixAnswer):])
		case strings.HasPrefix(msg, lanPrefixQuery):
			lr.handleQuery(strings.TrimSpace(msg[len(lanPrefixQuery):]), src)
		}
	}
}

func (lr *LanRendezvous) handlePayload(r role, rest string) {
	parts := strings.SplitN(rest, ":", 2)
	if len(parts) != 2 {
		return
	}
	room := parts[0]
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || len(payload) == 0 {
		return
	}

	lr.mu.RLock()
	w, ok := lr.waiters[r.name+":"+room]
	lr.mu.RUnlock()
	if !ok {
		return
	}
	token, err := OpenToken(roleKey(room, w.role), w.password, payload, r.prefix, maxLanTokenAge, time.Now())
	if err != nil {
		return
	}
	select {
	case w.ch <- token:
	default:
	}
}

func (lr *LanRendezvous) handleQuery(room string, src *net.UDPAddr) {
	lr.mu.RLock()
	payload, ok := lr.offers[room]
	conn := lr.sendConn
	lr.mu.RUnlock()
	if !ok || len(payload) == 0 || conn == nil || src == nil {
		return
	}
	packet := []byte(fmt.Sprintf("%s%s:%s", lanPrefixOffer, room, base64.RawURLEncoding.EncodeToString(payload)))
	for port := lanBasePort; port < lanBasePort+lanPortRange; port++ {
		if _, err := conn.WriteToUDP(packet, &net.UDPAddr{IP: src.IP, Port: port}); err != nil {
			lr.log.Debug("LAN: Query reply to %s:%d failed: %v", src.IP, port, err)
		}
	}
}

func (lr *LanRendezvous) sendPacket(data []byte, peerIPs []string) {
	lr.mu.RLock()
	conn := lr.sendConn
	lr.mu.RUnlock()
	if conn == nil {
		return
	}

	write := func(dst *net.UDPAddr) {
		if _, err := conn.WriteToUDP(data, dst); err != nil {
			lr.log.Debug("LAN: WriteToUDP %s failed: %v", dst, err)
		}
	}

	mIP := net.ParseIP(lanMulticastIP)
	loopIP := net.IPv4(127, 0, 0, 1)

	write(&net.UDPAddr{IP: mIP, Port: lanMulticastPort})
	for port := lanBasePort; port < lanBasePort+lanPortRange; port++ {
		write(&net.UDPAddr{IP: loopIP, Port: port})
		for _, bcast := range lr.broadcastIPs {
			write(&net.UDPAddr{IP: bcast, Port: port})
		}
		for _, ipStr := range peerIPs {
			if ipStr = strings.TrimSpace(ipStr); ipStr != "" {
				if addr, err := net.ResolveUDPAddr("udp4", fmt.Sprintf("%s:%d", ipStr, port)); err == nil {
					write(addr)
				} else {
					lr.log.Debug("LAN: Invalid peer IP %q: %v", ipStr, err)
				}
			}
		}
	}
}

func (lr *LanRendezvous) close() error {
	lr.mu.Lock()
	defer lr.mu.Unlock()
	if lr.closed {
		return nil
	}
	lr.closed = true
	close(lr.stopCh)
	var firstErr error
	for _, conn := range lr.listeners {
		if err := conn.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	lr.listeners = nil
	if lr.sendConn != nil {
		if err := lr.sendConn.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		lr.sendConn = nil
	}
	return firstErr
}
