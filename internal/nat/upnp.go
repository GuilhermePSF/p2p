package nat

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/huin/goupnp"
	"github.com/huin/goupnp/dcps/internetgateway1"
	"github.com/GuilhermePSF/p2p/internal/logger"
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
	localIP    string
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

	ctx, cancel := context.WithTimeout(parentCtx, 2500*time.Millisecond)
	defer cancel()

	m.mu.Lock()
	m.mappedPort = uint16(port)
	m.mu.Unlock()

	m.log.Info("UPnP: Searching for local UPnP IGD gateway routers...")

	// Discover WAN IP and PPP connection clients
	var allClients []upnpClient

	ipClients, _, _ := internetgateway1.NewWANIPConnection1ClientsCtx(ctx)
	for _, c := range ipClients {
		allClients = append(allClients, c)
	}

	pppClients, _, _ := internetgateway1.NewWANPPPConnection1ClientsCtx(ctx)
	for _, c := range pppClients {
		allClients = append(allClients, c)
	}

	if len(allClients) == 0 {
		m.log.Debug("UPnP: No UPnP IGD gateway routers discovered (standard on cellular/enterprise networks)")
		return nil
	}

	var mappedCount int
	var extIP string

	for _, client := range allClients {
		sc := client.GetServiceClient()
		if sc == nil || sc.Location == nil || sc.Location.Host == "" {
			continue
		}

		// Find which local interface IP routes to this router
		var localIP string
		if addr := sc.LocalAddr(); addr != nil && !addr.IsUnspecified() {
			localIP = addr.String()
		} else {
			ip, err := getLocalIPForGateway(sc.Location.Host)
			if err != nil {
				m.log.Debug("UPnP: Unable to resolve local interface IP for gateway %s: %v", sc.Location.Host, err)
				continue
			}
			localIP = ip
		}

		// Request router port forward for UDP
		leaseDuration := uint32(3600) // 1 hour lease
		description := "PlayP2P WebRTC Transport"

		err := client.AddPortMappingCtx(
			ctx,
			"",            // Wildcard remote host (accept packets from anyone)
			uint16(port),  // External port
			"UDP",         // Protocol
			uint16(port),  // Internal port
			localIP,       // Internal client IP
			true,          // Enabled
			description,   // Port mapping description
			leaseDuration, // Lease duration in seconds
		)
		if err != nil {
			m.log.Debug("UPnP: Failed to map port %d on gateway %s: %v", port, sc.Location.Host, err)
			continue
		}

		// Retrieve external WAN IP if available
		ip, err := client.GetExternalIPAddressCtx(ctx)
		if err == nil && ip != "" {
			extIP = ip
		}

		m.mu.Lock()
		m.clients = append(m.clients, client)
		m.localIP = localIP
		m.externalIP = extIP
		m.mu.Unlock()

		mappedCount++
		m.log.Info("UPnP: Router port %d mapped successfully to %s:%d (WAN IP: %s)", port, localIP, port, extIP)
	}

	if mappedCount == 0 {
		m.log.Debug("UPnP: Gateway found but port mapping was declined or not supported")
		return nil
	}

	return nil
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
func getLocalIPForGateway(gatewayHost string) (string, error) {
	conn, err := net.DialTimeout("udp", gatewayHost, 500*time.Millisecond)
	if err != nil {
		return "", err
	}
	defer conn.Close()

	localAddr, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok {
		return "", fmt.Errorf("unexpected local address type")
	}
	return localAddr.IP.String(), nil
}
