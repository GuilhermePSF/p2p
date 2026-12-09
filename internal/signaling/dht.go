package signaling

import (
	"context"
	"crypto/ed25519"
	"fmt"
	"net"
	"strings"

	"github.com/anacrolix/dht/v2"
	"github.com/anacrolix/dht/v2/bep44"
	"github.com/anacrolix/dht/v2/exts/getput"
	"github.com/anacrolix/dht/v2/krpc"
	analog "github.com/anacrolix/log"
	"github.com/anacrolix/torrent/bencode"
	"github.com/GuilhermePSF/p2p/internal/logger"
)

func init() {
	// Silence raw DHT library stderr output so it does not corrupt the TUI or terminal canvas
	analog.DefaultHandler = analog.DiscardHandler
}

// DHTConfig specifies initialization options for the DHT node.
type Config struct {
	Conn          net.PacketConn
	Bootstrap     bool
	StartingNodes []krpc.NodeInfo
	Logger        *logger.Logger
}

// DHTNode wraps the BitTorrent Kademlia DHT server for BEP 44 mutable data indexing.
type DHTNode struct {
	server *dht.Server
	conn   net.PacketConn
	log    *logger.Logger
}

// NewDHTNode creates a new DHT node connected to the public BitTorrent Mainline DHT.
func NewDHTNode(l *logger.Logger) (*DHTNode, error) {
	if l == nil {
		l = logger.DefaultLogger
	}

	conn, err := net.ListenPacket("udp4", "0.0.0.0:0")
	if err != nil {
		return nil, fmt.Errorf("listen dht udp socket: %w", err)
	}

	cfg := dht.NewDefaultServerConfig()
	cfg.Conn = conn
	cfg.StartingNodes = func() ([]dht.Addr, error) {
		return dht.GlobalBootstrapAddrs("udp4")
	}

	server, err := dht.NewServer(cfg)
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("init dht server: %w", err)
	}

	node := &DHTNode{
		server: server,
		conn:   conn,
		log:    l,
	}

	// Bootstrap in background asynchronously without blocking
	go func() {
		l.Info("Bootstrapping into BitTorrent Mainline DHT network...")
		stats, berr := server.Bootstrap()
		if berr != nil {
			l.Warn("DHT bootstrap notice: %v", berr)
		} else {
			l.Info("DHT bootstrap complete (%d addrs tried, %d responses, %d nodes in table)", stats.NumAddrsTried, stats.NumResponses, server.NumNodes())
		}
	}()

	return node, nil
}

// NewCustomDHTNode initializes a DHT node with custom socket configuration (ideal for unit testing).
func NewCustomDHTNode(cfg Config) (*DHTNode, error) {
	l := cfg.Logger
	if l == nil {
		l = logger.DefaultLogger
	}

	conn := cfg.Conn
	if conn == nil {
		var err error
		conn, err = net.ListenPacket("udp4", "127.0.0.1:0")
		if err != nil {
			return nil, err
		}
	}

	dhtCfg := dht.NewDefaultServerConfig()
	dhtCfg.Conn = conn
	dhtCfg.NoSecurity = true

	server, err := dht.NewServer(dhtCfg)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}

	for _, ni := range cfg.StartingNodes {
		_ = server.AddNode(ni)
	}

	return &DHTNode{
		server: server,
		conn:   conn,
		log:    l,
	}, nil
}

// Put announces a mutable item under the room's public key with the specified salt.
func (n *DHTNode) Put(ctx context.Context, target bep44.Target, salt []byte, payload []byte, privKey ed25519.PrivateKey) error {
	_, err := getput.Put(ctx, target, n.server, salt, func(seq int64) bep44.Put {
		item, err := bep44.NewItem(payload, salt, seq+1, 0, privKey)
		if err != nil {
			n.log.Error("Failed to build BEP44 item: %v", err)
			return bep44.Put{}
		}
		return item.ToPut()
	})
	return err
}

// Get queries the DHT for a mutable item and decodes the token.
func (n *DHTNode) Get(ctx context.Context, target bep44.Target, salt []byte, roomCode, password, expectedPrefix string) (string, error) {
	res, _, err := getput.Get(ctx, target, n.server, nil, salt)
	if err != nil {
		return "", err
	}
	if len(res.V) == 0 {
		return "", ErrOfferNotFound
	}

	// Try unpacking binary encrypted payload
	var raw []byte
	if err := bencode.Unmarshal(res.V, &raw); err == nil && len(raw) > 0 {
		if token, err := UnpackDHTToken(roomCode, password, raw); err == nil && strings.HasPrefix(token, expectedPrefix) {
			return token, nil
		}
	}

	// Fallback to legacy plain string
	var str string
	if err := bencode.Unmarshal(res.V, &str); err == nil && strings.HasPrefix(str, expectedPrefix) {
		return str, nil
	}

	return "", ErrOfferNotFound
}

// Server returns the underlying anacrolix dht.Server instance.
func (n *DHTNode) Server() *dht.Server {
	return n.server
}

// Addr returns the local UDP address of the DHT node.
func (n *DHTNode) Addr() net.Addr {
	if n.conn != nil {
		return n.conn.LocalAddr()
	}
	return nil
}

// Close gracefully closes the DHT node and UDP connection.
func (n *DHTNode) Close() error {
	if n.server != nil {
		n.server.Close()
	}
	if n.conn != nil {
		_ = n.conn.Close()
	}
	return nil
}
