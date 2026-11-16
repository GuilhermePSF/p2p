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
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/anacrolix/dht/v2"
	"github.com/anacrolix/dht/v2/bep44"
	"github.com/anacrolix/dht/v2/exts/getput"
	"github.com/anacrolix/dht/v2/krpc"
	analog "github.com/anacrolix/log"
	"github.com/anacrolix/torrent/bencode"
	"playp2p/internal/logger"
	"playp2p/internal/p2p"
)

func init() {
	// Silence raw DHT library stderr output so it does not corrupt the TUI or terminal canvas
	analog.DefaultHandler = analog.DiscardHandler
}

var (
	ErrTimeout       = errors.New("dht operation timed out")
	ErrRoomEmpty     = errors.New("room code cannot be empty")
	ErrOfferNotFound = errors.New("offer not found on dht")
)

// RoomSignaler facilitates peer-to-peer WebRTC signaling over the BitTorrent Mainline DHT using BEP 44,
// with fast local in-memory and local machine rendezvous for seamless same-PC and same-instance testing.
type RoomSignaler struct {
	server       *dht.Server
	conn         net.PacketConn
	log          *logger.Logger
	mu           sync.RWMutex
	closed       bool
	localOffers  map[string]string
	localAnswers map[string]string
	answerChans  map[string]chan string
	stopLoops    map[string]chan struct{}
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
		server:       server,
		conn:         conn,
		log:          l,
		localOffers:  make(map[string]string),
		localAnswers: make(map[string]string),
		answerChans:  make(map[string]chan string),
		stopLoops:    make(map[string]chan struct{}),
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
		server:       server,
		conn:         conn,
		log:          l,
		localOffers:  make(map[string]string),
		localAnswers: make(map[string]string),
		answerChans:  make(map[string]chan string),
		stopLoops:    make(map[string]chan struct{}),
	}, nil
}

// sanitizeRoomCode validates and sanitizes human-readable room codes,
// strictly enforcing an alphanumeric character set to prevent path traversal.
func sanitizeRoomCode(roomCode string) (string, error) {
	clean := strings.ToUpper(strings.TrimSpace(roomCode))
	if clean == "" {
		return "", ErrRoomEmpty
	}
	if len(clean) > 32 {
		return "", errors.New("room code too long (max 32 characters)")
	}
	for _, c := range clean {
		if !((c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_') {
			return "", errors.New("invalid character in room code (only A-Z, 0-9, -, _ allowed)")
		}
	}
	base := filepath.Base(clean)
	if base == "." || base == "/" || base == "\\" || base != clean {
		return "", errors.New("invalid room code path structure")
	}
	return clean, nil
}

// Local filesystem rendezvous helpers for instant same-PC discovery without relying on internet DHT routing
func rendezvousDir() string {
	uid := os.Getuid()
	if uid >= 0 {
		return filepath.Join(os.TempDir(), fmt.Sprintf("playp2p_rendezvous_%d", uid))
	}
	return filepath.Join(os.TempDir(), "playp2p_rendezvous")
}

func writeLocalRendezvous(roomCode, itemType, token string) {
	clean, err := sanitizeRoomCode(roomCode)
	if err != nil {
		return
	}
	dir := rendezvousDir()
	_ = os.MkdirAll(dir, 0700)
	filename := filepath.Join(dir, fmt.Sprintf("%s.%s", clean, itemType))
	_ = os.WriteFile(filename, []byte(token), 0600)
}

func readLocalRendezvous(roomCode, itemType string) string {
	clean, err := sanitizeRoomCode(roomCode)
	if err != nil {
		return ""
	}
	dir := rendezvousDir()
	filename := filepath.Join(dir, fmt.Sprintf("%s.%s", clean, itemType))
	data, err := os.ReadFile(filename)
	if err != nil {
		return ""
	}
	info, err := os.Stat(filename)
	if err == nil && time.Since(info.ModTime()) > 2*time.Hour {
		_ = os.Remove(filename)
		return ""
	}
	return strings.TrimSpace(string(data))
}

func cleanLocalRendezvous(roomCode string) {
	clean, err := sanitizeRoomCode(roomCode)
	if err != nil {
		return
	}
	dir := rendezvousDir()
	_ = os.Remove(filepath.Join(dir, fmt.Sprintf("%s.offer", clean)))
	_ = os.Remove(filepath.Join(dir, fmt.Sprintf("%s.answer", clean)))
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
	clean, err := sanitizeRoomCode(roomCode)
	if err != nil {
		return err
	}

	// 1. Store in local in-memory cache for same-process/same-instance instant resolution
	r.mu.Lock()
	r.localOffers[clean] = offerToken
	if stop, exists := r.stopLoops[clean]; exists {
		close(stop)
	}
	stopChan := make(chan struct{})
	r.stopLoops[clean] = stopChan
	r.mu.Unlock()

	// 2. Store in local filesystem rendezvous for instant same-PC discovery
	writeLocalRendezvous(clean, "offer", offerToken)

	// 3. Publish to BitTorrent Mainline DHT
	privKey, pub32 := DeriveRoomKeys(clean)
	salt := []byte("offer")
	target := bep44.MakeMutableTarget(pub32, salt)

	r.log.Info("Publishing offer to BitTorrent DHT for room [%s]...", clean)

	payload, err := PackDHTToken(clean, offerToken)
	if err != nil {
		return fmt.Errorf("pack offer token: %w", err)
	}

	putDHT := func(pCtx context.Context) {
		_, err := getput.Put(pCtx, target, r.server, salt, func(seq int64) bep44.Put {
			item, err := bep44.NewItem(payload, salt, seq+1, 0, privKey)
			if err != nil {
				r.log.Error("Failed to build BEP44 offer item: %v", err)
				return bep44.Put{}
			}
			return item.ToPut()
		})
		if err != nil {
			r.log.Warn("DHT put offer notice: %v", err)
		} else {
			r.log.Info("Offer successfully announced to BitTorrent DHT for room [%s]", clean)
		}
	}

	putDHT(ctx)

	// 4. Background re-announcer: keeps refreshing offer on DHT as node table grows
	go func() {
		ticker := time.NewTicker(6 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stopChan:
				return
			case <-ticker.C:
				pCtx, pCancel := context.WithTimeout(context.Background(), 15*time.Second)
				putDHT(pCtx)
				pCancel()
			}
		}
	}()

	return nil
}

func (r *RoomSignaler) cleanupRoom(clean string) {
	r.mu.Lock()
	if stop, ok := r.stopLoops[clean]; ok {
		close(stop)
		delete(r.stopLoops, clean)
	}
	if stop, ok := r.stopLoops[clean+"-answer"]; ok {
		close(stop)
		delete(r.stopLoops, clean+"-answer")
	}
	delete(r.answerChans, clean)
	r.mu.Unlock()
	cleanLocalRendezvous(clean)
}

// WaitForAnswer continuously polls the DHT for the Player's answer token under the room code.
func (r *RoomSignaler) WaitForAnswer(ctx context.Context, roomCode string) (string, error) {
	clean, err := sanitizeRoomCode(roomCode)
	if err != nil {
		return "", err
	}

	// 1. Check in-memory cache
	r.mu.Lock()
	if ans, ok := r.localAnswers[clean]; ok && ans != "" {
		r.mu.Unlock()
		r.cleanupRoom(clean)
		r.log.Info("Received player answer from local instance!")
		return ans, nil
	}
	ansChan := make(chan string, 1)
	r.answerChans[clean] = ansChan
	r.mu.Unlock()

	defer r.cleanupRoom(clean)

	// 2. Check local machine rendezvous
	if ans := readLocalRendezvous(clean, "answer"); ans != "" && strings.HasPrefix(ans, "P2P-ANSWER-") {
		r.log.Info("Received player answer from local machine rendezvous!")
		return ans, nil
	}

	// 3. Query BitTorrent DHT
	_, pub32 := DeriveRoomKeys(clean)
	salt := []byte("answer")
	target := bep44.MakeMutableTarget(pub32, salt)

	r.log.Info("Waiting for player answer on BitTorrent DHT for room [%s]...", clean)

	resultChan := make(chan string, 1)

	// Local rendezvous polling goroutine
	go func() {
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if ans := readLocalRendezvous(clean, "answer"); ans != "" && strings.HasPrefix(ans, "P2P-ANSWER-") {
					r.log.Info("Received player answer from local machine rendezvous!")
					select {
					case resultChan <- ans:
					default:
					}
					return
				}
			}
		}
	}()

	// Remote DHT query goroutine with ample traversal timeout
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}

			queryCtx, queryCancel := context.WithTimeout(ctx, 25*time.Second)
			res, _, err := getput.Get(queryCtx, target, r.server, nil, salt)
			queryCancel()

			if err == nil && len(res.V) > 0 {
				var raw []byte
				if err := bencode.Unmarshal(res.V, &raw); err == nil && len(raw) > 0 {
					if ans, err := UnpackDHTToken(clean, raw); err == nil && strings.HasPrefix(ans, "P2P-ANSWER-") {
						r.log.Info("Received and decrypted player answer from BitTorrent DHT!")
						select {
						case resultChan <- ans:
						default:
						}
						return
					}
				}
				var answer string
				if err := bencode.Unmarshal(res.V, &answer); err == nil && strings.HasPrefix(answer, "P2P-ANSWER-") {
					r.log.Info("Received player answer from BitTorrent DHT!")
					select {
					case resultChan <- answer:
					default:
					}
					return
				}
			}

			select {
			case <-ctx.Done():
				return
			case <-time.After(1 * time.Second):
			}
		}
	}()

	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case ans := <-ansChan:
		r.log.Info("Received player answer from local notification!")
		return ans, nil
	case ans := <-resultChan:
		return ans, nil
	}
}

// GetOffer queries the DHT for the Host's offer token under the specified room code.
func (r *RoomSignaler) GetOffer(ctx context.Context, roomCode string) (string, error) {
	clean, err := sanitizeRoomCode(roomCode)
	if err != nil {
		return "", err
	}

	// 1. Check in-memory cache (instant resolution for same-instance)
	r.mu.RLock()
	if offer, ok := r.localOffers[clean]; ok && offer != "" {
		r.mu.RUnlock()
		r.log.Info("Resolved room [%s] offer from local instance", clean)
		return offer, nil
	}
	r.mu.RUnlock()

	// 2. Check local machine rendezvous (instant resolution for same-PC)
	if offer := readLocalRendezvous(clean, "offer"); offer != "" && strings.HasPrefix(offer, "P2P-OFFER-") {
		r.log.Info("Resolved room [%s] offer from local machine rendezvous", clean)
		return offer, nil
	}

	// 3. Query BitTorrent DHT
	_, pub32 := DeriveRoomKeys(clean)
	salt := []byte("offer")
	target := bep44.MakeMutableTarget(pub32, salt)

	r.log.Info("Resolving room [%s] on BitTorrent DHT...", clean)

	resultChan := make(chan string, 1)

	// Goroutine 1: Continuous local rendezvous check
	go func() {
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if offer := readLocalRendezvous(clean, "offer"); offer != "" && strings.HasPrefix(offer, "P2P-OFFER-") {
					r.log.Info("Resolved room [%s] offer from local machine rendezvous", clean)
					select {
					case resultChan <- offer:
					default:
					}
					return
				}
			}
		}
	}()

	// Goroutine 2: DHT lookup loop with full traversal allowance (not aborted prematurely)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}

			// Allow up to 25s per traversal iteration (giving Kademlia time to route properly)
			queryCtx, queryCancel := context.WithTimeout(ctx, 25*time.Second)
			res, _, err := getput.Get(queryCtx, target, r.server, nil, salt)
			queryCancel()

			if err == nil && len(res.V) > 0 {
				var raw []byte
				if err := bencode.Unmarshal(res.V, &raw); err == nil && len(raw) > 0 {
					if offer, err := UnpackDHTToken(clean, raw); err == nil && strings.HasPrefix(offer, "P2P-OFFER-") {
						r.log.Info("Resolved and decrypted room [%s] offer from BitTorrent DHT", clean)
						select {
						case resultChan <- offer:
						default:
						}
						return
					}
				}
				var offer string
				if err := bencode.Unmarshal(res.V, &offer); err == nil && strings.HasPrefix(offer, "P2P-OFFER-") {
					r.log.Info("Resolved room [%s] offer from BitTorrent DHT", clean)
					select {
					case resultChan <- offer:
					default:
					}
					return
				}
			}

			select {
			case <-ctx.Done():
				return
			case <-time.After(1 * time.Second):
			}
		}
	}()

	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case offer := <-resultChan:
		return offer, nil
	}
}

// PublishAnswer publishes the Player's answer token on the DHT under the room code.
func (r *RoomSignaler) PublishAnswer(ctx context.Context, roomCode, answerToken string) error {
	clean, err := sanitizeRoomCode(roomCode)
	if err != nil {
		return err
	}

	// 1. Store in memory and notify local waiter if any
	r.mu.Lock()
	r.localAnswers[clean] = answerToken
	if ch, ok := r.answerChans[clean]; ok {
		select {
		case ch <- answerToken:
		default:
		}
	}
	if stop, exists := r.stopLoops[clean+"-answer"]; exists {
		close(stop)
	}
	stopChan := make(chan struct{})
	r.stopLoops[clean+"-answer"] = stopChan
	r.mu.Unlock()

	// 2. Store in local machine rendezvous
	writeLocalRendezvous(clean, "answer", answerToken)

	// 3. Publish to BitTorrent DHT
	privKey, pub32 := DeriveRoomKeys(clean)
	salt := []byte("answer")
	target := bep44.MakeMutableTarget(pub32, salt)

	r.log.Info("Publishing answer to BitTorrent DHT for room [%s]...", clean)

	payload, err := PackDHTToken(clean, answerToken)
	if err != nil {
		return fmt.Errorf("pack answer token: %w", err)
	}

	putDHT := func(pCtx context.Context) {
		_, err := getput.Put(pCtx, target, r.server, salt, func(seq int64) bep44.Put {
			item, err := bep44.NewItem(payload, salt, seq+1, 0, privKey)
			if err != nil {
				r.log.Error("Failed to build BEP44 answer item: %v", err)
				return bep44.Put{}
			}
			return item.ToPut()
		})
		if err != nil {
			r.log.Warn("DHT put answer notice: %v", err)
		} else {
			r.log.Info("Answer successfully announced to BitTorrent DHT for room [%s]", clean)
		}
	}

	putDHT(ctx)

	// 4. Background re-announcer: keeps refreshing answer on DHT as node table grows
	go func() {
		ticker := time.NewTicker(6 * time.Second)
		defer ticker.Stop()
		maxLifetime := time.After(3 * time.Minute)
		for {
			select {
			case <-stopChan:
				return
			case <-maxLifetime:
				return
			case <-ticker.C:
				pCtx, pCancel := context.WithTimeout(context.Background(), 15*time.Second)
				putDHT(pCtx)
				pCancel()
			}
		}
	}()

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
	for _, stop := range r.stopLoops {
		close(stop)
	}
	r.stopLoops = nil
	if r.server != nil {
		r.server.Close()
	}
	if r.conn != nil {
		_ = r.conn.Close()
	}
	return nil
}

// GenerateRandomRoomCode generates a cryptographically random, collision-resistant room code.
// Uses Crockford Base32 characters (excluding confusing 0/O, 1/I) for >1 trillion combinations.
func GenerateRandomRoomCode() string {
	const charset = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 8)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		// Fallback if system entropy read fails
		return fmt.Sprintf("ROOM-%04d", time.Now().UnixNano()%10000)
	}
	for i := range b {
		b[i] = charset[b[i]%byte(len(charset))]
	}
	return fmt.Sprintf("%s-%s", string(b[:4]), string(b[4:]))
}
