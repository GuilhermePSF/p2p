package nat

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/GuilhermePSF/p2p/internal/logger"
	"github.com/huin/goupnp"
	"github.com/huin/goupnp/dcps/internetgateway1"
)

// upnpClient represents a generic interface for UPnP WAN connection services.
type upnpClient interface {
	AddPortMappingCtx(ctx context.Context, NewRemoteHost string, NewExternalPort uint16, NewProtocol string, NewInternalPort uint16, NewInternalClient string, NewEnabled bool, NewPortMappingDescription string, NewLeaseDuration uint32) error
	DeletePortMappingCtx(ctx context.Context, NewRemoteHost string, NewExternalPort uint16, NewProtocol string) error
	GetExternalIPAddressCtx(ctx context.Context) (NewExternalIPAddress string, err error)
	GetServiceClient() *goupnp.ServiceClient
}

// PortMapper manages automatic router port forwarding using UPnP IGD (Internet Gateway Device).
// When enabled, it converts restrictive home NAT into Full Cone / Open NAT, guaranteeing
// direct WebRTC hole punching even when the remote peer is behind a restrictive NAT.
type PortMapper struct {
	log        *logger.Logger
	mu         sync.Mutex
	clients    []upnpClient
	mappedPort uint16
	externalIP string
	closed     bool
}

// NewPortMapper creates a new PortMapper instance.
func NewPortMapper(log *logger.Logger) *PortMapper {
	if log == nil {
		log = logger.DefaultLogger
	}
	return &PortMapper{
		log: log,
	}
}

// ForwardPort discovers local UPnP IGD routers and requests an automatic UDP port mapping.
// This operation is performed with a tight timeout to ensure it never blocks or delays connection setup.
func (m *PortMapper) ForwardPort(parentCtx context.Context, port int) error {
	if port <= 0 || port > 65535 {
		return fmt.Errorf("invalid port number: %d", port)
	}

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return fmt.Errorf("port mapper already closed")
	}
	m.mu.Unlock()

	ctx, cancel := context.WithTimeout(parentCtx, 3*time.Second)
	defer cancel()

	m.mu.Lock()
	m.mappedPort = uint16(port)
	m.mu.Unlock()

	m.log.Info("UPnP: Searching for local UPnP IGD gateway routers...")
	allClients := m.discoverClients(ctx)
	if len(allClients) == 0 {
		m.log.Debug("UPnP: No UPnP IGD gateway routers discovered (standard on cellular/enterprise networks)")
		return nil
	}

	var mappedCount int
	for _, client := range allClients {
		if m.mapClient(ctx, client, uint16(port)) {
			mappedCount++
		}
	}
	if mappedCount == 0 {
		m.log.Debug("UPnP: Gateway found but port mapping was declined or not supported")
	}
	return nil
}

func (m *PortMapper) discoverClients(ctx context.Context) []upnpClient {
	var (
		wg         sync.WaitGroup
		ipClients  []*internetgateway1.WANIPConnection1
		ipErrs     []error
		ipErr      error
		pppClients []*internetgateway1.WANPPPConnection1
		pppErrs    []error
		pppErr     error
	)

	// Query both UPnP services in parallel so neither starves the other's >=1s SSDP timeout.
	wg.Add(2)
	go func() {
		defer wg.Done()
		ipClients, ipErrs, ipErr = internetgateway1.NewWANIPConnection1ClientsCtx(ctx)
	}()
	go func() {
		defer wg.Done()
		pppClients, pppErrs, pppErr = internetgateway1.NewWANPPPConnection1ClientsCtx(ctx)
	}()
	wg.Wait()

	m.logDiscoveryErrors("WANIPConnection1", ipErrs, ipErr)
	m.logDiscoveryErrors("WANPPPConnection1", pppErrs, pppErr)

	all := make([]upnpClient, 0, len(ipClients)+len(pppClients))
	for _, c := range ipClients {
		all = append(all, c)
	}
	for _, c := range pppClients {
		all = append(all, c)
	}
	return all
}

func (m *PortMapper) logDiscoveryErrors(service string, devErrs []error, err error) {
	if err != nil {
		m.log.Debug("UPnP: %s discovery failed: %v", service, err)
	}
	for _, devErr := range devErrs {
		if devErr != nil {
			m.log.Debug("UPnP: %s device error: %v", service, devErr)
		}
	}
}

func (m *PortMapper) mapClient(ctx context.Context, client upnpClient, port uint16) bool {
	sc := client.GetServiceClient()
	if sc == nil || sc.Location == nil || sc.Location.Host == "" {
		return false
	}

	localIP, err := resolveLocalIP(ctx, sc, m.log)
	if err != nil {
		m.log.Debug("UPnP: Unable to resolve local interface IP for gateway %s: %v", sc.Location.Host, err)
		return false
	}

	const leaseDuration = uint32(3600) // 1 hour lease
	if err := client.AddPortMappingCtx(ctx, "", port, "UDP", port, localIP, true, "p2p WebRTC Transport", leaseDuration); err != nil {
		m.log.Debug("UPnP: Failed to map port %d on gateway %s: %v", port, sc.Location.Host, err)
		return false
	}

	var extIP string
	if ip, err := client.GetExternalIPAddressCtx(ctx); err != nil {
		m.log.Debug("UPnP: Failed to query external IP from gateway %s: %v", sc.Location.Host, err)
	} else if parsed := net.ParseIP(ip); parsed != nil && !parsed.IsUnspecified() && !parsed.IsLoopback() {
		extIP = parsed.String()
	}

	m.mu.Lock()
	m.clients = append(m.clients, client)
	if extIP != "" {
		m.externalIP = extIP
	}
	m.mu.Unlock()

	m.log.Info("UPnP: Router port %d mapped successfully to %s:%d (WAN IP: %s)", port, localIP, port, extIP)
	return true
}

func resolveLocalIP(ctx context.Context, sc *goupnp.ServiceClient, log *logger.Logger) (string, error) {
	if addr := sc.LocalAddr(); addr != nil && !addr.IsUnspecified() {
		return addr.String(), nil
	}
	return getLocalIPForGateway(ctx, sc.Location.Host, log)
}

// ExternalIP returns the external WAN IP discovered via UPnP, or empty string if unavailable.
func (m *PortMapper) ExternalIP() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.externalIP
}

// Close gracefully releases any active UPnP port mappings from the router.
func (m *PortMapper) Close() {
	m.mu.Lock()
	if m.closed || len(m.clients) == 0 || m.mappedPort == 0 {
		m.closed = true
		m.mu.Unlock()
		return
	}
	m.closed = true
	clients := m.clients
	port := m.mappedPort
	m.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()

	for _, client := range clients {
		if err := client.DeletePortMappingCtx(ctx, "", port, "UDP"); err != nil {
			m.log.Debug("UPnP: Failed to delete port mapping for port %d: %v", port, err)
		}
	}
	m.log.Debug("UPnP: Port mappings released cleanly.")
}

// getLocalIPForGateway determines the local outbound IPv4 address that communicates with the given gateway.
func getLocalIPForGateway(ctx context.Context, gatewayHost string, log *logger.Logger) (string, error) {
	dialer := &net.Dialer{Timeout: 500 * time.Millisecond}
	conn, err := dialer.DialContext(ctx, "udp", gatewayHost)
	if err != nil {
		return "", err
	}
	defer func() {
		if cerr := conn.Close(); cerr != nil {
			log.Debug("UPnP: Closing probe socket for %s: %v", gatewayHost, cerr)
		}
	}()

	localAddr, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok {
		return "", fmt.Errorf("unexpected local address type")
	}
	return localAddr.IP.String(), nil
}
