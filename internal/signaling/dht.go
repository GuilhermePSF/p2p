package signaling

import (
	"context"
	"crypto/ed25519"
	"fmt"
	"net"
	"time"

	"github.com/GuilhermePSF/p2p/internal/logger"
	"github.com/anacrolix/dht/v2"
	"github.com/anacrolix/dht/v2/bep44"
	"github.com/anacrolix/dht/v2/exts/getput"
	analog "github.com/anacrolix/log"
	"github.com/anacrolix/torrent/bencode"
)

const maxDHTTokenAge = 5 * time.Minute

var silentDHTLog = func() analog.Logger {
	l := analog.NewLogger("dht")
	l.Handlers = []analog.Handler{analog.DiscardHandler}
	return l
}()

func init() {
	// Silence raw DHT/getput stderr output so it does not corrupt the terminal UI.
	analog.DefaultHandler = analog.DiscardHandler
	analog.Default = silentDHTLog
}

// DHTNode wraps the BitTorrent Mainline Kademlia DHT for BEP 44 mutable items.
type DHTNode struct {
	server *dht.Server
	conn   net.PacketConn
	log    *logger.Logger
}

// NewDHTNode creates a DHT node connected to the public BitTorrent Mainline DHT.
func NewDHTNode(l *logger.Logger) (*DHTNode, error) {
	if l == nil {
		l = logger.DefaultLogger
	}
	lc := &net.ListenConfig{}
	conn, err := lc.ListenPacket(context.Background(), "udp4", "0.0.0.0:0")
	if err != nil {
		return nil, fmt.Errorf("listen dht udp socket: %w", err)
	}

	cfg := dht.NewDefaultServerConfig()
	cfg.Conn = conn
	cfg.Logger = silentDHTLog
	cfg.StartingNodes = func() ([]dht.Addr, error) {
		return dht.GlobalBootstrapAddrs("udp4")
	}

	server, err := dht.NewServer(cfg)
	if err != nil {
		if cerr := conn.Close(); cerr != nil {
			l.Debug("DHT: Closing socket after init error: %v", cerr)
		}
		return nil, fmt.Errorf("init dht server: %w", err)
	}

	go func() {
		l.Info("Bootstrapping into BitTorrent Mainline DHT network...")
		stats, err := server.Bootstrap()
		if err != nil {
			l.Warn("DHT bootstrap notice: %v", err)
			return
		}
		l.Info("DHT bootstrap complete (%d addrs tried, %d responses, %d nodes in table)", stats.NumAddrsTried, stats.NumResponses, server.NumNodes())
	}()

	return &DHTNode{server: server, conn: conn, log: l}, nil
}

func (n *DHTNode) name() string { return "DHT" }

func (n *DHTNode) publish(ctx context.Context, r role, room, password, token string, _ []string) error {
	privKey, pub32 := DeriveRoomKeys(room)
	salt := roleSalt(r)
	sealRoom := roleKey(room, r)
	target := bep44.MakeMutableTarget(pub32, salt)

	n.log.Info("DHT: Announcing %s for room [%s]...", r.name, room)

	putOnce := func(timeout time.Duration) {
		payload, err := SealToken(sealRoom, password, token, time.Now())
		if err != nil {
			n.log.Debug("DHT: Failed to seal %s: %v", r.name, err)
			return
		}
		pCtx, cancel := context.WithTimeout(analog.ContextWithLogger(ctx, silentDHTLog), timeout)
		defer cancel()
		if err := n.Put(pCtx, target, salt, payload, privKey); err != nil {
			n.log.Debug("DHT put %s notice: %v", r.name, err)
		}
	}

	go func() {
		putOnce(10 * time.Second)
		runBackoff(ctx, []time.Duration{2 * time.Second, 5 * time.Second, 15 * time.Second, 30 * time.Second, 90 * time.Second}, func() {
			putOnce(12 * time.Second)
		})
	}()
	return nil
}

func (n *DHTNode) await(ctx context.Context, r role, room, password string, _ []string) (string, error) {
	_, pub32 := DeriveRoomKeys(room)
	salt := roleSalt(r)
	sealRoom := roleKey(room, r)
	target := bep44.MakeMutableTarget(pub32, salt)

	for i := 0; ; i++ {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		timeout := 8 * time.Second
		if i > 1 {
			timeout = 15 * time.Second
		}
		qCtx, cancel := context.WithTimeout(analog.ContextWithLogger(ctx, silentDHTLog), timeout)
		token, err := n.Get(qCtx, target, salt, sealRoom, password, r.prefix)
		cancel()
		if err == nil && token != "" {
			return token, nil
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// Put announces a signed BEP 44 mutable item under the room's public key and salt.
func (n *DHTNode) Put(ctx context.Context, target bep44.Target, salt, payload []byte, privKey ed25519.PrivateKey) error {
	const maxBEP44ValueBytes = 1000
	if len(payload) > maxBEP44ValueBytes {
		return fmt.Errorf("bep44 payload too large: %d bytes (max %d)", len(payload), maxBEP44ValueBytes)
	}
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

// Get fetches and decrypts a fresh, authenticated BEP 44 mutable item.
func (n *DHTNode) Get(ctx context.Context, target bep44.Target, salt []byte, roomCode, password, expectedPrefix string) (string, error) {
	res, _, err := getput.Get(ctx, target, n.server, nil, salt)
	if err != nil {
		return "", err
	}
	var raw []byte
	if err := bencode.Unmarshal(res.V, &raw); err != nil || len(raw) == 0 {
		return "", ErrOfferNotFound
	}
	token, err := OpenToken(roomCode, password, raw, expectedPrefix, maxDHTTokenAge, time.Now())
	if err != nil {
		return "", ErrOfferNotFound
	}
	return token, nil
}

// Server returns the underlying anacrolix dht.Server instance.
func (n *DHTNode) Server() *dht.Server { return n.server }

// Addr returns the local UDP address of the DHT node.
func (n *DHTNode) Addr() net.Addr {
	if n.conn != nil {
		return n.conn.LocalAddr()
	}
	return nil
}

func (n *DHTNode) close() error {
	if n.server != nil {
		n.server.Close()
	}
	if n.conn != nil {
		return n.conn.Close()
	}
	return nil
}
