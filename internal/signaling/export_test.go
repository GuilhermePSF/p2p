package signaling

import (
	"context"
	"net"

	"github.com/GuilhermePSF/p2p/internal/logger"
	"github.com/anacrolix/dht/v2"
	"github.com/anacrolix/dht/v2/krpc"
)

// Config configures a custom DHTNode for isolated tests.
type Config struct {
	Conn          net.PacketConn
	StartingNodes []krpc.NodeInfo
	Logger        *logger.Logger
}

// NewCustomDHTNode initializes an isolated DHT node for unit tests.
func NewCustomDHTNode(cfg Config) (*DHTNode, error) {
	l := cfg.Logger
	if l == nil {
		l = logger.DefaultLogger
	}
	conn := cfg.Conn
	if conn == nil {
		var err error
		lc := &net.ListenConfig{}
		conn, err = lc.ListenPacket(context.Background(), "udp4", "127.0.0.1:0")
		if err != nil {
			return nil, err
		}
	}

	dhtCfg := dht.NewDefaultServerConfig()
	dhtCfg.Conn = conn
	dhtCfg.NoSecurity = true

	server, err := dht.NewServer(dhtCfg)
	if err != nil {
		if cerr := conn.Close(); cerr != nil {
			l.Debug("DHT: Closing custom socket after init error: %v", cerr)
		}
		return nil, err
	}
	for _, ni := range cfg.StartingNodes {
		if err := server.AddNode(ni); err != nil {
			l.Debug("DHT: AddNode %v failed: %v", ni.Addr, err)
		}
	}
	return &DHTNode{server: server, conn: conn, log: l}, nil
}

// NewCustomSignaler creates an isolated RoomSignaler (LAN + custom DHT; no public WSS traffic) for tests.
func NewCustomSignaler(cfg Config) (*RoomSignaler, error) {
	l := cfg.Logger
	if l == nil {
		l = logger.DefaultLogger
	}
	dhtNode, err := NewCustomDHTNode(cfg)
	if err != nil {
		return nil, err
	}
	return newSignaler(l, dhtNode, NewLanRendezvous(l), dhtNode), nil
}
