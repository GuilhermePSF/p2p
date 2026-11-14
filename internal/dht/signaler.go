package dht

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	mathrand "math/rand"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/anacrolix/dht/v2"
	"github.com/anacrolix/dht/v2/bep44"
	"github.com/anacrolix/dht/v2/exts/getput"
	"github.com/anacrolix/dht/v2/krpc"
	"github.com/anacrolix/torrent/bencode"
	"playp2p/internal/logger"
	"playp2p/internal/p2p"
)

var (
	ErrTimeout       = errors.New("dht operation timed out")
	ErrRoomEmpty     = errors.New("room code cannot be empty")
	ErrOfferNotFound = errors.New("offer not found on dht")
)

// RoomSignaler facilitates peer-to-peer WebRTC signaling over the BitTorrent Mainline DHT using BEP 44.
type RoomSignaler struct {
	server *dht.Server
	conn   net.PacketConn
	log    *logger.Logger
	mu     sync.RWMutex
	closed bool
}

// Config specifies initialization options for the DHT RoomSignaler.
type Config struct {
	Conn          net.PacketConn
	Bootstrap     bool
	StartingNodes []krpc.NodeInfo
	Logger        *logger.Logger
}

// NewRoomSignaler creates a new DHT node connected to the public BitTorrent Mainline DHT.
func NewRoomSignaler(l *logger.Logger) (*RoomSignaler, error) {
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

	s := &RoomSignaler{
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

	return s, nil
}

// NewCustomSignaler allows creating a RoomSignaler with custom socket and starting nodes (ideal for tests and isolated LANs).
func NewCustomSignaler(cfg Config) (*RoomSignaler, error) {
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

	return &RoomSignaler{
		server: server,
		conn:   conn,
		log:    l,
	}, nil
}

// DeriveRoomKeys returns a deterministic Ed25519 keypair and public key bytes from a human-readable room code.
func DeriveRoomKeys(roomCode string) (ed25519.PrivateKey, [32]byte) {
	clean := strings.ToUpper(strings.TrimSpace(roomCode))
	seed := sha256.Sum256([]byte("playp2p:v1:room:" + clean))
	privKey := ed25519.NewKeyFromSeed(seed[:])
	pubKey := privKey.Public().(ed25519.PublicKey)
	var pub32 [32]byte
	copy(pub32[:], pubKey)
	return privKey, pub32
}

// PackDHTToken serializes and encrypts a token into an ultra-compact binary payload fitting well within BEP 44's 1000-byte limit.
func PackDHTToken(roomCode, token string) ([]byte, error) {
	typeByte, compressed, err := p2p.TokenToCompressedBytes(token)
	if err != nil {
		typeByte = 0x00
		compressed = []byte(token)
	}

	key := sha256.Sum256([]byte("playp2p:v1:dht-payload:" + strings.ToUpper(strings.TrimSpace(roomCode))))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, fmt.Errorf("cipher init: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("gcm init: %w", err)
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("nonce gen: %w", err)
	}

	encrypted := gcm.Seal(nil, nonce, compressed, nil)
	result := make([]byte, 1+len(nonce)+len(encrypted))
	result[0] = typeByte
	copy(result[1:], nonce)
	copy(result[1+len(nonce):], encrypted)
	return result, nil
}

// UnpackDHTToken decrypts and reconstructs a token from its binary DHT representation.
func UnpackDHTToken(roomCode string, data []byte) (string, error) {
	if len(data) < 1 {
		return "", errors.New("dht data empty")
	}
	typeByte := data[0]

	key := sha256.Sum256([]byte("playp2p:v1:dht-payload:" + strings.ToUpper(strings.TrimSpace(roomCode))))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return "", fmt.Errorf("cipher init: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("gcm init: %w", err)
	}

	nonceSize := gcm.NonceSize()
	if len(data) < 1+nonceSize {
		return "", errors.New("dht data too short for nonce")
	}

	nonce := data[1 : 1+nonceSize]
	ciphertext := data[1+nonceSize:]

	compressed, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("decrypt dht payload: %w", err)
	}

	if typeByte == 0x00 {
		return string(compressed), nil
	}
	return p2p.CompressedBytesToToken(typeByte, compressed), nil
}

// PublishOffer announces the Host's compressed offer token on the DHT under the room code.
func (r *RoomSignaler) PublishOffer(ctx context.Context, roomCode, offerToken string) error {
	if strings.TrimSpace(roomCode) == "" {
		return ErrRoomEmpty
	}

	privKey, pub32 := DeriveRoomKeys(roomCode)
	salt := []byte("offer")
	target := bep44.MakeMutableTarget(pub32, salt)

	r.log.Info("Publishing offer to BitTorrent DHT for room [%s]...", strings.ToUpper(roomCode))

	payload, err := PackDHTToken(roomCode, offerToken)
	if err != nil {
		return fmt.Errorf("pack offer token: %w", err)
	}

	_, err = getput.Put(ctx, target, r.server, salt, func(seq int64) bep44.Put {
		item, err := bep44.NewItem(payload, salt, seq+1, 0, privKey)
		if err != nil {
			r.log.Error("Failed to build BEP44 offer item: %v", err)
			return bep44.Put{}
		}
		return item.ToPut()
	})
	if err != nil {
		return fmt.Errorf("dht put offer: %w", err)
	}

	r.log.Info("Offer successfully announced to BitTorrent DHT for room [%s]", strings.ToUpper(roomCode))
	return nil
}

// WaitForAnswer continuously polls the DHT for the Player's answer token under the room code.
func (r *RoomSignaler) WaitForAnswer(ctx context.Context, roomCode string) (string, error) {
	if strings.TrimSpace(roomCode) == "" {
		return "", ErrRoomEmpty
	}

	_, pub32 := DeriveRoomKeys(roomCode)
	salt := []byte("answer")
	target := bep44.MakeMutableTarget(pub32, salt)

	r.log.Info("Waiting for player answer on BitTorrent DHT for room [%s]...", strings.ToUpper(roomCode))

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-ticker.C:
			queryCtx, queryCancel := context.WithTimeout(ctx, 4*time.Second)
			res, _, err := getput.Get(queryCtx, target, r.server, nil, salt)
			queryCancel()
			if err == nil && len(res.V) > 0 {
				var raw []byte
				if err := bencode.Unmarshal(res.V, &raw); err == nil && len(raw) > 0 {
					if ans, err := UnpackDHTToken(roomCode, raw); err == nil && strings.HasPrefix(ans, "P2P-ANSWER-") {
						r.log.Info("Received and decrypted player answer from BitTorrent DHT!")
						return ans, nil
					}
				}
				var answer string
				if err := bencode.Unmarshal(res.V, &answer); err == nil && strings.HasPrefix(answer, "P2P-ANSWER-") {
					r.log.Info("Received player answer from BitTorrent DHT!")
					return answer, nil
				}
			}
		}
	}
}

// GetOffer queries the DHT for the Host's offer token under the specified room code.
func (r *RoomSignaler) GetOffer(ctx context.Context, roomCode string) (string, error) {
	if strings.TrimSpace(roomCode) == "" {
		return "", ErrRoomEmpty
	}

	_, pub32 := DeriveRoomKeys(roomCode)
	salt := []byte("offer")
	target := bep44.MakeMutableTarget(pub32, salt)

	r.log.Info("Resolving room [%s] on BitTorrent DHT...", strings.ToUpper(roomCode))

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		default:
		}

		queryCtx, queryCancel := context.WithTimeout(ctx, 4*time.Second)
		res, _, err := getput.Get(queryCtx, target, r.server, nil, salt)
		queryCancel()
		if err == nil && len(res.V) > 0 {
			var raw []byte
			if err := bencode.Unmarshal(res.V, &raw); err == nil && len(raw) > 0 {
				if offer, err := UnpackDHTToken(roomCode, raw); err == nil && strings.HasPrefix(offer, "P2P-OFFER-") {
					r.log.Info("Resolved and decrypted room [%s] offer from BitTorrent DHT", strings.ToUpper(roomCode))
					return offer, nil
				}
			}
			var offer string
			if err := bencode.Unmarshal(res.V, &offer); err == nil && strings.HasPrefix(offer, "P2P-OFFER-") {
				r.log.Info("Resolved room [%s] offer from BitTorrent DHT", strings.ToUpper(roomCode))
				return offer, nil
			}
		}

		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-ticker.C:
		}
	}
}

// PublishAnswer publishes the Player's answer token on the DHT under the room code.
func (r *RoomSignaler) PublishAnswer(ctx context.Context, roomCode, answerToken string) error {
	if strings.TrimSpace(roomCode) == "" {
		return ErrRoomEmpty
	}

	privKey, pub32 := DeriveRoomKeys(roomCode)
	salt := []byte("answer")
	target := bep44.MakeMutableTarget(pub32, salt)

	r.log.Info("Publishing answer to BitTorrent DHT for room [%s]...", strings.ToUpper(roomCode))

	payload, err := PackDHTToken(roomCode, answerToken)
	if err != nil {
		return fmt.Errorf("pack answer token: %w", err)
	}

	_, err = getput.Put(ctx, target, r.server, salt, func(seq int64) bep44.Put {
		item, err := bep44.NewItem(payload, salt, seq+1, 0, privKey)
		if err != nil {
			r.log.Error("Failed to build BEP44 answer item: %v", err)
			return bep44.Put{}
		}
		return item.ToPut()
	})
	if err != nil {
		return fmt.Errorf("dht put answer: %w", err)
	}

	r.log.Info("Answer successfully announced to BitTorrent DHT for room [%s]", strings.ToUpper(roomCode))
	return nil
}

// Server returns the underlying dht.Server instance.
func (r *RoomSignaler) Server() *dht.Server {
	return r.server
}

// Addr returns the local UDP address of the DHT node.
func (r *RoomSignaler) Addr() net.Addr {
	if r.conn != nil {
		return r.conn.LocalAddr()
	}
	return nil
}

// Close terminates the DHT node and packet connection.
func (r *RoomSignaler) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	r.closed = true
	if r.server != nil {
		r.server.Close()
	}
	if r.conn != nil {
		_ = r.conn.Close()
	}
	return nil
}

// GenerateRandomRoomCode generates a clean, readable room code like LAVA-4291 or MINE-8910.
func GenerateRandomRoomCode() string {
	nouns := []string{"LAVA", "IRON", "GOLD", "RED", "BLUE", "CAVE", "MINE", "BASE", "NODE", "PORT", "CRAFT", "ZONE"}
	r := mathrand.New(mathrand.NewSource(time.Now().UnixNano()))
	n := r.Intn(9000) + 1000
	noun := nouns[r.Intn(len(nouns))]
	return fmt.Sprintf("%s-%04d", noun, n)
}
