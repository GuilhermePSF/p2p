package signaling

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/anacrolix/dht/v2"
	"github.com/anacrolix/dht/v2/bep44"
	"github.com/GuilhermePSF/p2p/internal/logger"
	"github.com/GuilhermePSF/p2p/internal/protocol"
)

// RoomSignaler facilitates multi-tier peer-to-peer WebRTC signaling across:
// 1. In-memory / same-process caches (0ms)
// 2. Local filesystem rendezvous for same-PC instances (1ms)
// 3. Local WiFi and LAN subnets via UDP multicast/broadcast (<10ms)
// 4. Public HTTPS/WSS mesh over standard TLS port 443 (<500ms)
// 5. Global BitTorrent Mainline DHT via BEP 44 (fully decentralized fallback)
type RoomSignaler struct {
	dhtNode      *DHTNode
	lan          *LanRendezvous
	wss          *WssRendezvous
	log          *logger.Logger
	mu           sync.RWMutex
	closed       bool
	localOffers  map[string]string
	localAnswers map[string]string
	answerChans  map[string]chan string
	stopLoops    map[string]chan struct{}
}

// NewRoomSignaler creates a new multi-tier RoomSignaler connected to LAN, WSS, and DHT.
func NewRoomSignaler(l *logger.Logger) (*RoomSignaler, error) {
	if l == nil {
		l = logger.DefaultLogger
	}

	dhtNode, err := NewDHTNode(l)
	if err != nil {
		return nil, fmt.Errorf("init dht node: %w", err)
	}

	return &RoomSignaler{
		dhtNode:      dhtNode,
		lan:          NewLanRendezvous(l),
		wss:          NewWssRendezvous(l),
		log:          l,
		localOffers:  make(map[string]string),
		localAnswers: make(map[string]string),
		answerChans:  make(map[string]chan string),
		stopLoops:    make(map[string]chan struct{}),
	}, nil
}

// NewCustomSignaler allows creating a RoomSignaler with custom socket and starting nodes (ideal for isolated tests).
func NewCustomSignaler(cfg Config) (*RoomSignaler, error) {
	l := cfg.Logger
	if l == nil {
		l = logger.DefaultLogger
	}

	dhtNode, err := NewCustomDHTNode(cfg)
	if err != nil {
		return nil, err
	}

	return &RoomSignaler{
		dhtNode:      dhtNode,
		lan:          NewLanRendezvous(l),
		wss:          NewWssRendezvous(l),
		log:          l,
		localOffers:  make(map[string]string),
		localAnswers: make(map[string]string),
		answerChans:  make(map[string]chan string),
		stopLoops:    make(map[string]chan struct{}),
	}, nil
}

// PublishOffer announces the Host's offer token across memory, local filesystem, LAN, WSS, and DHT.
func (r *RoomSignaler) PublishOffer(ctx context.Context, roomCode, password, offerToken string, peerIP ...string) error {
	clean, err := SanitizeRoomCode(roomCode)
	if err != nil {
		return err
	}

	// 1. Store in local in-memory cache for same-process instant resolution
	r.mu.Lock()
	r.localOffers[clean] = offerToken
	if stop, exists := r.stopLoops[clean]; exists {
		close(stop)
	}
	stopChan := make(chan struct{})
	r.stopLoops[clean] = stopChan
	r.mu.Unlock()

	// 2. Store in local filesystem rendezvous for instant same-PC discovery
	if err := writeLocalRendezvous(clean, "offer", offerToken); err != nil {
		r.log.Debug("Failed to write local offer: %v", err)
	}

	// 3. Serialize and encrypt payload
	payload, err := PackDHTToken(clean, password, offerToken)
	if err != nil {
		return fmt.Errorf("pack offer token: %w", err)
	}

	// 4. Announce on local WiFi / LAN subnet for sub-10ms same-network discovery
	if r.lan != nil {
		r.lan.BroadcastOffer(clean, payload, peerIP...)
	}

	// 5. Announce on public HTTPS/WSS mesh for instant (<500ms) cross-network discovery
	if r.wss != nil {
		_ = r.wss.PublishOffer(ctx, clean, offerToken)
	}

	// 6. Publish to BitTorrent Mainline DHT
	privKey, pub32 := DeriveRoomKeys(clean)
	salt := []byte("offer")
	target := bep44.MakeMutableTarget(pub32, salt)

	r.log.Info("Publishing offer to BitTorrent DHT for room [%s]...", clean)

	putDHT := func(pCtx context.Context) {
		if r.dhtNode == nil {
			return
		}
		err := r.dhtNode.Put(pCtx, target, salt, payload, privKey)
		if err != nil {
			r.log.Warn("DHT put offer notice: %v", err)
		} else {
			r.log.Info("Offer successfully announced to BitTorrent DHT for room [%s]", clean)
		}
	}

	// Initial announcement
	go func() {
		pCtx, pCancel := context.WithTimeout(context.Background(), 10*time.Second)
		putDHT(pCtx)
		pCancel()
	}()

	// Background fast-start re-announcer
	go func() {
		delays := []time.Duration{
			1 * time.Second,
			2 * time.Second,
			4 * time.Second,
			7 * time.Second,
			10 * time.Second,
		}
		delayIdx := 0
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-stopChan:
				return
			case <-ticker.C:
				if r.lan != nil {
					r.lan.BroadcastOffer(clean, payload, peerIP...)
				}
				pCtx, pCancel := context.WithTimeout(context.Background(), 12*time.Second)
				putDHT(pCtx)
				pCancel()

				if delayIdx < len(delays)-1 {
					delayIdx++
					ticker.Reset(delays[delayIdx])
				}
			}
		}
	}()

	return nil
}

func (r *RoomSignaler) cleanupRoom(clean string) {
	r.mu.Lock()
	delete(r.answerChans, clean)
	r.mu.Unlock()
}

// WaitForAnswer continuously polls memory, local machine, LAN, WSS, and DHT for the Player's answer token.
func (r *RoomSignaler) WaitForAnswer(ctx context.Context, roomCode, password string) (string, error) {
	clean, err := SanitizeRoomCode(roomCode)
	if err != nil {
		return "", err
	}

	// Create a cancellable context for all spawned goroutines
	pollCtx, pollCancel := context.WithCancel(context.Background())
	defer pollCancel()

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
	if ans := readLocalRendezvous(clean, "answer"); ans != "" && strings.HasPrefix(ans, protocol.AnswerPrefix) {
		r.log.Info("Received player answer from local machine rendezvous!")
		return ans, nil
	}

	// 3. Start LAN answer listener
	var lanAnsChan <-chan string
	if r.lan != nil {
		lanAnsChan = r.lan.WaitForAnswer(ctx, clean, password)
	}

	// 4. Start public HTTPS/WSS mesh answer listener
	var wssAnsChan <-chan string
	if r.wss != nil {
		ch := make(chan string, 1)
		wssAnsChan = ch
		go func() {
			if ans, err := r.wss.WaitForAnswer(ctx, clean); err == nil && ans != "" {
				select {
				case ch <- ans:
				default:
				}
			}
		}()
	}

	// 5. Query BitTorrent DHT
	_, pub32 := DeriveRoomKeys(clean)
	salt := []byte("answer")
	target := bep44.MakeMutableTarget(pub32, salt)

	r.log.Info("Waiting for player answer on LAN, WSS & BitTorrent DHT for room [%s]...", clean)

	resultChan := make(chan string, 1)

	// Local rendezvous polling goroutine
	go func() {
		ticker := time.NewTicker(300 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-pollCtx.Done():
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				if ans := readLocalRendezvous(clean, "answer"); ans != "" && strings.HasPrefix(ans, protocol.AnswerPrefix) {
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

	// Remote DHT query goroutine with adaptive traversal timeouts
	go func() {
		iteration := 0
		for {
			select {
			case <-pollCtx.Done():
				return
			case <-ctx.Done():
				return
			default:
			}

			timeout := 8 * time.Second
			if iteration > 1 {
				timeout = 15 * time.Second
			}
			iteration++

			queryCtx, queryCancel := context.WithTimeout(ctx, timeout)
			ans, err := r.dhtNode.Get(queryCtx, target, salt, clean, password, protocol.AnswerPrefix)
			queryCancel()

			if err == nil && ans != "" {
				r.log.Info("Received and decrypted player answer from BitTorrent DHT!")
				select {
				case resultChan <- ans:
				default:
				}
				return
			}

			select {
			case <-pollCtx.Done():
				return
			case <-ctx.Done():
				return
			case <-time.After(500 * time.Millisecond):
			}
		}
	}()

	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case ans := <-ansChan:
		r.log.Info("Received player answer from local notification!")
		return ans, nil
	case ans := <-lanAnsChan:
		r.log.Info("Received player answer instantly from local LAN/WiFi discovery!")
		return ans, nil
	case ans := <-wssAnsChan:
		r.log.Info("Received player answer instantly from public HTTPS/WSS mesh (< 500ms)!")
		return ans, nil
	case ans := <-resultChan:
		return ans, nil
	}
}

// GetOffer queries all tiers (memory, local machine, LAN broadcast, WSS, BitTorrent DHT) for the Host's offer token.
func (r *RoomSignaler) GetOffer(ctx context.Context, roomCode, password string, peerIP ...string) (string, error) {
	clean, err := SanitizeRoomCode(roomCode)
	if err != nil {
		return "", err
	}

	// Create a cancellable context for all spawned goroutines
	pollCtx, pollCancel := context.WithCancel(context.Background())
	defer pollCancel()

	// 1. Check in-memory cache
	r.mu.RLock()
	if offer, ok := r.localOffers[clean]; ok && offer != "" {
		r.mu.RUnlock()
		r.log.Info("Resolved room [%s] offer from local instance", clean)
		return offer, nil
	}
	r.mu.RUnlock()

	// 2. Check local machine rendezvous
	if offer := readLocalRendezvous(clean, "offer"); offer != "" && strings.HasPrefix(offer, protocol.OfferPrefix) {
		r.log.Info("Resolved room [%s] offer from local machine rendezvous", clean)
		return offer, nil
	}

	// 3. Start LAN discovery query
	var lanOfferChan <-chan string
	if r.lan != nil {
		lanOfferChan = r.lan.QueryOffer(ctx, clean, password, peerIP...)
	}

	// 4. Start public HTTPS/WSS mesh query
	var wssOfferChan <-chan string
	if r.wss != nil {
		ch := make(chan string, 1)
		wssOfferChan = ch
		go func() {
			if offer, err := r.wss.GetOffer(ctx, clean); err == nil && offer != "" {
				select {
				case ch <- offer:
				default:
				}
			}
		}()
	}

	// 5. Query BitTorrent DHT
	_, pub32 := DeriveRoomKeys(clean)
	salt := []byte("offer")
	target := bep44.MakeMutableTarget(pub32, salt)

	r.log.Info("Resolving room [%s] on LAN, WSS & BitTorrent DHT...", clean)

	resultChan := make(chan string, 1)

	// Local rendezvous polling goroutine
	go func() {
		ticker := time.NewTicker(300 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-pollCtx.Done():
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				if offer := readLocalRendezvous(clean, "offer"); offer != "" && strings.HasPrefix(offer, protocol.OfferPrefix) {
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

	// Remote DHT query goroutine with adaptive traversal timeouts
	go func() {
		iteration := 0
		for {
			select {
			case <-pollCtx.Done():
				return
			case <-ctx.Done():
				return
			default:
			}

			timeout := 8 * time.Second
			if iteration > 1 {
				timeout = 15 * time.Second
			}
			iteration++

			queryCtx, queryCancel := context.WithTimeout(ctx, timeout)
			offer, err := r.dhtNode.Get(queryCtx, target, salt, clean, password, protocol.OfferPrefix)
			queryCancel()

			if err == nil && offer != "" {
				r.log.Info("Resolved room [%s] offer from BitTorrent DHT", clean)
				select {
				case resultChan <- offer:
				default:
				}
				return
			}

			select {
			case <-pollCtx.Done():
				return
			case <-ctx.Done():
				return
			case <-time.After(500 * time.Millisecond):
			}
		}
	}()

	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case offer := <-lanOfferChan:
		r.log.Info("Resolved room [%s] offer instantly from local LAN/WiFi discovery!", clean)
		return offer, nil
	case offer := <-wssOfferChan:
		r.log.Info("Resolved room [%s] offer instantly from public HTTPS/WSS mesh (< 500ms)!", clean)
		return offer, nil
	case offer := <-resultChan:
		return offer, nil
	}
}

// PublishAnswer publishes the Player's answer token on memory, local file, LAN, WSS, and DHT.
func (r *RoomSignaler) PublishAnswer(ctx context.Context, roomCode, password, answerToken string, peerIP ...string) error {
	clean, err := SanitizeRoomCode(roomCode)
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
	if err := writeLocalRendezvous(clean, "answer", answerToken); err != nil {
		r.log.Debug("Failed to write local answer: %v", err)
	}

	// 3. Serialize and encrypt payload
	payload, err := PackDHTToken(clean, password, answerToken)
	if err != nil {
		return fmt.Errorf("pack answer token: %w", err)
	}

	// 4. Announce on local WiFi / LAN subnet for sub-10ms same-network discovery
	if r.lan != nil {
		r.lan.BroadcastAnswer(clean, payload, peerIP...)
	}

	// 5. Announce on public HTTPS/WSS mesh for instant (<500ms) cross-network delivery
	if r.wss != nil {
		_ = r.wss.PublishAnswer(ctx, clean, answerToken)
	}

	// 6. Publish to BitTorrent DHT
	privKey, pub32 := DeriveRoomKeys(clean)
	salt := []byte("answer")
	target := bep44.MakeMutableTarget(pub32, salt)

	r.log.Info("Publishing answer to BitTorrent DHT for room [%s]...", clean)

	putDHT := func(pCtx context.Context) {
		if r.dhtNode == nil {
			return
		}
		err := r.dhtNode.Put(pCtx, target, salt, payload, privKey)
		if err != nil {
			r.log.Warn("DHT put answer notice: %v", err)
		} else {
			r.log.Info("Answer successfully announced to BitTorrent DHT for room [%s]", clean)
		}
	}

	// Initial announcement
	go func() {
		pCtx, pCancel := context.WithTimeout(context.Background(), 10*time.Second)
		putDHT(pCtx)
		pCancel()
	}()

	// Background fast-start re-announcer
	go func() {
		delays := []time.Duration{
			1 * time.Second,
			2 * time.Second,
			4 * time.Second,
			7 * time.Second,
			10 * time.Second,
		}
		delayIdx := 0
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()
		maxLifetime := time.After(3 * time.Minute)

		for {
			select {
			case <-stopChan:
				return
			case <-maxLifetime:
				return
			case <-ticker.C:
				if r.lan != nil {
					r.lan.BroadcastAnswer(clean, payload, peerIP...)
				}
				pCtx, pCancel := context.WithTimeout(context.Background(), 12*time.Second)
				putDHT(pCtx)
				pCancel()

				if delayIdx < len(delays)-1 {
					delayIdx++
					ticker.Reset(delays[delayIdx])
				}
			}
		}
	}()

	return nil
}

// Server returns the underlying dht.Server instance.
func (r *RoomSignaler) Server() *dht.Server {
	if r.dhtNode != nil {
		return r.dhtNode.Server()
	}
	return nil
}

// Addr returns the local UDP address of the DHT node.
func (r *RoomSignaler) Addr() net.Addr {
	if r.dhtNode != nil {
		return r.dhtNode.Addr()
	}
	return nil
}

// Close terminates all signaling listeners, background loops, and sockets.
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
	if r.lan != nil {
		r.lan.Close()
	}
	if r.wss != nil {
		r.wss.Close()
	}
	if r.dhtNode != nil {
		_ = r.dhtNode.Close()
	}
	return nil
}
