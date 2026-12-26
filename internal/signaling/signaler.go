package signaling

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/GuilhermePSF/p2p/internal/logger"
	"github.com/GuilhermePSF/p2p/internal/protocol"
	"github.com/anacrolix/dht/v2"
)

var (
	// ErrRoomEmpty indicates an empty room code was provided.
	ErrRoomEmpty = errors.New("room code cannot be empty")

	// ErrOfferNotFound indicates no valid token was found for the room.
	ErrOfferNotFound = errors.New("offer not found on signaling mesh")
)

type role struct {
	name        string
	prefix      string
	tag         string        // optional per-offer tag so stale answers never match a new session
	maxLifetime time.Duration // 0 means until replaced or Close()
}

func answerRoleForOffer(offerToken string) role {
	r := roleAnswer
	if offerToken != "" {
		r.tag = OfferTag(offerToken)
	}
	return r
}

func roleKey(room string, r role) string {
	if r.tag == "" {
		return room
	}
	return room + ":" + r.tag
}

func roleSalt(r role) []byte {
	if r.tag == "" {
		return []byte(r.name)
	}
	return []byte(r.name + ":" + r.tag)
}

var (
	roleOffer  = role{name: "offer", prefix: protocol.OfferPrefix}
	roleAnswer = role{name: "answer", prefix: protocol.AnswerPrefix, maxLifetime: 3 * time.Minute}
)

// transport is implemented by every signaling backend (LAN, WSS, DHT).
type transport interface {
	name() string
	publish(ctx context.Context, r role, room, password, token string, peerIPs []string) error
	await(ctx context.Context, r role, room, password string, peerIPs []string) (string, error)
	close() error
}

// RoomSignaler is the facade that publishes to and races all configured signaling transports:
// LAN/Wi-Fi (UDP multicast/broadcast/loopback), HTTPS/WSS (ntfy on port 443), and BitTorrent DHT (BEP 44).
type RoomSignaler struct {
	dhtNode    *DHTNode
	transports []transport
	log        *logger.Logger
	mu         sync.Mutex
	closed     bool
	cancels    map[string]context.CancelFunc
}

// NewRoomSignaler creates a RoomSignaler connected to LAN, WSS, and BitTorrent Mainline DHT.
func NewRoomSignaler(l *logger.Logger) (*RoomSignaler, error) {
	if l == nil {
		l = logger.DefaultLogger
	}
	dhtNode, err := NewDHTNode(l)
	if err != nil {
		return nil, fmt.Errorf("init dht node: %w", err)
	}
	return newSignaler(l, dhtNode, NewLanRendezvous(l), NewWssRendezvous(l), dhtNode), nil
}

func newSignaler(l *logger.Logger, dhtNode *DHTNode, transports ...transport) *RoomSignaler {
	return &RoomSignaler{
		dhtNode:    dhtNode,
		transports: transports,
		log:        l,
		cancels:    make(map[string]context.CancelFunc),
	}
}

// PublishOffer announces the host's offer token on all transports.
func (s *RoomSignaler) PublishOffer(ctx context.Context, roomCode, password, offerToken string, peerIP ...string) error {
	return s.publish(ctx, roleOffer, roomCode, password, offerToken, peerIP)
}

// PublishAnswer announces the client's answer token on all transports.
func (s *RoomSignaler) PublishAnswer(ctx context.Context, roomCode, password, answerToken string, peerIP ...string) error {
	return s.publish(ctx, roleAnswer, roomCode, password, answerToken, peerIP)
}

// WaitForAnswer races all transports for the client's answer token.
func (s *RoomSignaler) WaitForAnswer(ctx context.Context, roomCode, password string, peerIP ...string) (string, error) {
	return s.await(ctx, roleAnswer, roomCode, password, peerIP)
}

// GetOffer races all transports for the host's offer token.
func (s *RoomSignaler) GetOffer(ctx context.Context, roomCode, password string, peerIP ...string) (string, error) {
	return s.await(ctx, roleOffer, roomCode, password, peerIP)
}

// PublishAnswerForOffer announces an answer bound to a specific offer token.
func (s *RoomSignaler) PublishAnswerForOffer(ctx context.Context, roomCode, password, offerToken, answerToken string, peerIP ...string) error {
	return s.publish(ctx, answerRoleForOffer(offerToken), roomCode, password, answerToken, peerIP)
}

// WaitForAnswerForOffer races all transports for an answer bound to a specific offer token.
func (s *RoomSignaler) WaitForAnswerForOffer(ctx context.Context, roomCode, password, offerToken string, peerIP ...string) (string, error) {
	return s.await(ctx, answerRoleForOffer(offerToken), roomCode, password, peerIP)
}

// CancelOffer stops re-broadcasting an offer and clears cached LAN replies for the room.
func (s *RoomSignaler) CancelOffer(roomCode string) {
	clean, err := SanitizeRoomCode(roomCode)
	if err != nil {
		return
	}
	key := roleOffer.name + ":" + clean
	s.mu.Lock()
	if cancel, ok := s.cancels[key]; ok {
		cancel()
		delete(s.cancels, key)
	}
	s.mu.Unlock()
	for _, t := range s.transports {
		if lr, ok := t.(*LanRendezvous); ok {
			lr.clearOffer(clean)
		}
	}
}

func (s *RoomSignaler) publish(ctx context.Context, r role, roomCode, password, token string, peerIPs []string) error {
	clean, err := SanitizeRoomCode(roomCode)
	if err != nil {
		return err
	}

	key := r.name + ":" + clean
	baseCtx := context.WithoutCancel(ctx)
	var pubCtx context.Context
	var cancel context.CancelFunc
	if r.maxLifetime > 0 {
		pubCtx, cancel = context.WithTimeout(baseCtx, r.maxLifetime)
	} else {
		pubCtx, cancel = context.WithCancel(baseCtx)
	}

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		cancel()
		return errors.New("signaler closed")
	}
	if prev, ok := s.cancels[key]; ok {
		prev()
	}
	s.cancels[key] = cancel
	s.mu.Unlock()

	for _, t := range s.transports {
		if err := t.publish(pubCtx, r, clean, password, token, peerIPs); err != nil {
			s.log.Debug("%s publish %s error: %v", t.name(), r.name, err)
		}
	}
	return nil
}

func (s *RoomSignaler) await(ctx context.Context, r role, roomCode, password string, peerIPs []string) (string, error) {
	clean, err := SanitizeRoomCode(roomCode)
	if err != nil {
		return "", err
	}

	s.mu.Lock()
	closed := s.closed
	s.mu.Unlock()
	if closed {
		return "", errors.New("signaler closed")
	}

	type result struct {
		token     string
		transport string
	}
	resCh := make(chan result, 1)
	pollCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	for _, t := range s.transports {
		go func(tr transport) {
			tok, err := tr.await(pollCtx, r, clean, password, peerIPs)
			if err != nil || tok == "" {
				return
			}
			select {
			case resCh <- result{token: tok, transport: tr.name()}:
				cancel()
			default:
			}
		}(t)
	}

	select {
	case res := <-resCh:
		s.log.Info("Resolved %s for room [%s] via %s", r.name, clean, res.transport)
		return res.token, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// Server returns the underlying dht.Server instance.
func (s *RoomSignaler) Server() *dht.Server {
	if s.dhtNode != nil {
		return s.dhtNode.Server()
	}
	return nil
}

// Addr returns the local UDP address of the DHT node.
func (s *RoomSignaler) Addr() net.Addr {
	if s.dhtNode != nil {
		return s.dhtNode.Addr()
	}
	return nil
}

// Close cancels all active publish loops and closes every transport.
func (s *RoomSignaler) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	for _, cancel := range s.cancels {
		cancel()
	}
	s.cancels = nil
	var firstErr error
	for _, t := range s.transports {
		if err := t.close(); err != nil {
			s.log.Debug("%s close error: %v", t.name(), err)
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

func runBackoff(ctx context.Context, delays []time.Duration, fn func()) {
	for i := 0; ; i++ {
		d := delays[len(delays)-1]
		if i < len(delays) {
			d = delays[i]
		}
		if !sleepCtx(ctx, d) {
			return
		}
		fn()
	}
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
