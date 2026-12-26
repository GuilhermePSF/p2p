package signaling_test

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/GuilhermePSF/p2p/internal/logger"
	"github.com/GuilhermePSF/p2p/internal/signaling"
	"github.com/GuilhermePSF/p2p/internal/tunnel"
	"github.com/anacrolix/dht/v2/krpc"
)

func TestDHT_RoomKeysDeterminism(t *testing.T) {
	k1, pub1 := signaling.DeriveRoomKeys("craft-89")
	k2, pub2 := signaling.DeriveRoomKeys("CRAFT-89  ")

	if pub1 != pub2 {
		t.Fatalf("expected identical public keys for case-insensitive room code")
	}
	if string(k1) != string(k2) {
		t.Fatalf("expected identical private keys for case-insensitive room code")
	}
}

func TestDHT_LocalRoomHandshake(t *testing.T) {
	log := logger.DefaultLogger

	// Create two local UDP listeners
	c1, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen c1: %v", err)
	}
	c2, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen c2: %v", err)
	}

	u1 := c1.LocalAddr().(*net.UDPAddr)
	u2 := c2.LocalAddr().(*net.UDPAddr)

	s1, err := signaling.NewCustomSignaler(signaling.Config{
		Conn:   c1,
		Logger: log,
	})
	if err != nil {
		t.Fatalf("failed to init s1: %v", err)
	}
	defer s1.Close()

	s2, err := signaling.NewCustomSignaler(signaling.Config{
		Conn:   c2,
		Logger: log,
	})
	if err != nil {
		t.Fatalf("failed to init s2: %v", err)
	}
	defer s2.Close()

	// Interconnect the two local DHT nodes
	_ = s1.Server().AddNode(krpc.NodeInfo{
		Addr: krpc.NodeAddr{IP: u2.IP, Port: u2.Port},
		ID:   s2.Server().ID(),
	})
	_ = s2.Server().AddNode(krpc.NodeInfo{
		Addr: krpc.NodeAddr{IP: u1.IP, Port: u1.Port},
		ID:   s1.Server().ID(),
	})

	room := "MINECRAFT-99"
	offerToken := "P2P-OFFER-SIMULATED-OFFER-12345678"
	answerToken := "P2P-ANSWER-SIMULATED-ANSWER-87654321"

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// 1. Host (s1) publishes Offer
	if err := s1.PublishOffer(ctx, room, "", offerToken); err != nil {
		t.Fatalf("publish offer failed: %v", err)
	}

	// 2. Client (s2) gets Offer
	retrievedOffer, err := s2.GetOffer(ctx, room, "")
	if err != nil {
		t.Fatalf("get offer failed: %v", err)
	}
	if retrievedOffer != offerToken {
		t.Fatalf("expected offer %q, got %q", offerToken, retrievedOffer)
	}

	// 3. Client (s2) publishes Answer
	if err := s2.PublishAnswer(ctx, room, "", answerToken); err != nil {
		t.Fatalf("publish answer failed: %v", err)
	}

	// 4. Host (s1) waits for and receives Answer
	retrievedAnswer, err := s1.WaitForAnswer(ctx, room, "")
	if err != nil {
		t.Fatalf("wait for answer failed: %v", err)
	}
	if retrievedAnswer != answerToken {
		t.Fatalf("expected answer %q, got %q", answerToken, retrievedAnswer)
	}
}

func TestDHT_PackUnpack(t *testing.T) {
	room := "LAVA-4291"
	hp := tunnel.NewHostPeer(tunnel.HostConfig{TargetPort: 25565})
	defer hp.Close()

	token, err := hp.Init(t.Context())
	if err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	packed, err := signaling.SealToken(room, "", token, time.Now())
	if err != nil {
		t.Fatalf("SealToken: %v", err)
	}

	if len(packed) > 900 {
		t.Fatalf("packed token %d bytes exceeds safe BEP 44 limit (900)", len(packed))
	}

	unpacked, err := signaling.OpenToken(room, "", packed, "P2P-OFFER-", 2*time.Minute, time.Now())
	if err != nil {
		t.Fatalf("OpenToken: %v", err)
	}

	if unpacked != token {
		t.Fatalf("unpacked token mismatch")
	}

	// Unpacking with wrong room code or password must fail authentication
	if _, err = signaling.OpenToken("WRONG-9999", "", packed, "P2P-OFFER-", 2*time.Minute, time.Now()); err == nil {
		t.Fatalf("expected error unpacking with wrong room code, got nil")
	}
	if _, err = signaling.OpenToken(room, "wrong-pass", packed, "P2P-OFFER-", 2*time.Minute, time.Now()); err == nil {
		t.Fatalf("expected error unpacking with wrong password, got nil")
	}
}

func TestDHT_SameMachineTwoNodesRendezvous(t *testing.T) {
	log := logger.DefaultLogger
	c1, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("c1: %v", err)
	}
	c2, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("c2: %v", err)
	}

	s1, err := signaling.NewCustomSignaler(signaling.Config{Conn: c1, Logger: log})
	if err != nil {
		t.Fatalf("s1: %v", err)
	}
	defer s1.Close()

	s2, err := signaling.NewCustomSignaler(signaling.Config{Conn: c2, Logger: log})
	if err != nil {
		t.Fatalf("s2: %v", err)
	}
	defer s2.Close()

	room := "SAMEMACHINE-9999"
	offerToken := "P2P-OFFER-SAME-PC-12345"
	answerToken := "P2P-ANSWER-SAME-PC-54321"

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Host publishes offer
	if err := s1.PublishOffer(ctx, room, "", offerToken); err != nil {
		t.Fatalf("publish offer: %v", err)
	}

	// Joiner (separate process/node on same PC) gets offer
	retrievedOffer, err := s2.GetOffer(ctx, room, "")
	if err != nil {
		t.Fatalf("get offer: %v", err)
	}
	if retrievedOffer != offerToken {
		t.Fatalf("expected offer %s, got %s", offerToken, retrievedOffer)
	}

	// Joiner publishes answer
	if err := s2.PublishAnswer(ctx, room, "", answerToken); err != nil {
		t.Fatalf("publish answer: %v", err)
	}

	// Host waits for answer
	retrievedAnswer, err := s1.WaitForAnswer(ctx, room, "")
	if err != nil {
		t.Fatalf("wait for answer: %v", err)
	}
	if retrievedAnswer != answerToken {
		t.Fatalf("expected answer %s, got %s", answerToken, retrievedAnswer)
	}
}

func TestDHT_PathTraversalRejected(t *testing.T) {
	log := logger.DefaultLogger
	c, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	s, err := signaling.NewCustomSignaler(signaling.Config{Conn: c, Logger: log})
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	defer s.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	maliciousRooms := []string{
		"../../etc/passwd",
		"../foo",
		"ROOM/BAR",
		"ROOM\\BAZ",
		"ROOM*CODE",
		"ROOM;RM -RF",
		"VERY_LONG_ROOM_CODE_THAT_EXCEEDS_THIRTY_TWO_CHARACTERS_LIMIT_FOR_SAFETY",
	}

	for _, room := range maliciousRooms {
		if err := s.PublishOffer(ctx, room, "", "P2P-OFFER-TEST"); err == nil {
			t.Fatalf("expected path traversal/invalid room %q to be rejected, got nil error", room)
		}
		if _, err := s.GetOffer(ctx, room, ""); err == nil {
			t.Fatalf("expected get with invalid room %q to be rejected, got nil error", room)
		}
	}
}

func TestDHT_RandomRoomCodeEntropy(t *testing.T) {
	seen := make(map[string]bool)
	for i := 0; i < 100; i++ {
		code := signaling.GenerateRandomRoomCode()
		if len(code) != 9 || code[4] != '-' {
			t.Fatalf("expected XXXX-XXXX format (length 9), got %q", code)
		}
		if seen[code] {
			t.Fatalf("unexpected collision in 100 generated random codes: %s", code)
		}
		seen[code] = true
	}
}

func TestDHT_LANDiscovery(t *testing.T) {
	log := logger.DefaultLogger
	c1, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen c1: %v", err)
	}
	c2, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen c2: %v", err)
	}

	s1, err := signaling.NewCustomSignaler(signaling.Config{Conn: c1, Logger: log})
	if err != nil {
		t.Fatalf("s1: %v", err)
	}
	defer s1.Close()

	s2, err := signaling.NewCustomSignaler(signaling.Config{Conn: c2, Logger: log})
	if err != nil {
		t.Fatalf("s2: %v", err)
	}
	defer s2.Close()

	room := "LANTEST-7788"
	offerToken := "P2P-OFFER-LAN-SPEED-DISCOVERY-1234"
	answerToken := "P2P-ANSWER-LAN-SPEED-DISCOVERY-3214"

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 1. Host publishes offer
	if err := s1.PublishOffer(ctx, room, "", offerToken); err != nil {
		t.Fatalf("publish offer: %v", err)
	}

	// 2. Client gets offer via local LAN / loopback rendezvous
	retrievedOffer, err := s2.GetOffer(ctx, room, "")
	if err != nil {
		t.Fatalf("get offer: %v", err)
	}
	if retrievedOffer != offerToken {
		t.Fatalf("expected offer %q, got %q", offerToken, retrievedOffer)
	}

	// 3. Client publishes answer
	if err := s2.PublishAnswer(ctx, room, "", answerToken); err != nil {
		t.Fatalf("publish answer: %v", err)
	}

	// 4. Host receives answer
	retrievedAnswer, err := s1.WaitForAnswer(ctx, room, "")
	if err != nil {
		t.Fatalf("wait for answer: %v", err)
	}
	if retrievedAnswer != answerToken {
		t.Fatalf("expected answer %q, got %q", answerToken, retrievedAnswer)
	}
}

func TestAnswerBoundToOfferTag(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	log := logger.DefaultLogger
	c1, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen c1: %v", err)
	}
	c2, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen c2: %v", err)
	}

	host, err := signaling.NewCustomSignaler(signaling.Config{Conn: c1, Logger: log})
	if err != nil {
		t.Fatalf("host: %v", err)
	}
	defer host.Close()
	client, err := signaling.NewCustomSignaler(signaling.Config{Conn: c2, Logger: log})
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	defer client.Close()

	room := "RECONN-1"
	offer1 := "P2P-OFFER-FIRST-SESSION"
	offer2 := "P2P-OFFER-SECOND-SESSION"
	ans1 := "P2P-ANSWER-OLD-SESSION"
	ans2 := "P2P-ANSWER-NEW-SESSION"

	if err := host.PublishOffer(ctx, room, "", offer1); err != nil {
		t.Fatalf("PublishOffer failed: %v", err)
	}
	waitCtx, waitCancel := context.WithTimeout(ctx, 250*time.Millisecond)
	defer waitCancel()
	ansCh := make(chan string, 1)
	go func() {
		if got, err := host.WaitForAnswerForOffer(waitCtx, room, "", offer2); err == nil {
			ansCh <- got
		}
	}()
	time.Sleep(40 * time.Millisecond)
	if err := client.PublishAnswerForOffer(ctx, room, "", offer1, ans1); err != nil {
		t.Fatalf("PublishAnswerForOffer(offer1) failed: %v", err)
	}
	select {
	case got := <-ansCh:
		t.Fatalf("WaitForAnswerForOffer(offer2) accepted stale answer %q from offer1", got)
	case <-time.After(120 * time.Millisecond):
	}

	freshCtx, freshCancel := context.WithTimeout(ctx, 2*time.Second)
	defer freshCancel()
	gotCh := make(chan string, 1)
	go func() {
		if got, err := host.WaitForAnswerForOffer(freshCtx, room, "", offer2); err == nil {
			gotCh <- got
		}
	}()
	time.Sleep(40 * time.Millisecond)
	if err := client.PublishAnswerForOffer(ctx, room, "", offer2, ans2); err != nil {
		t.Fatalf("PublishAnswerForOffer(offer2) failed: %v", err)
	}
	select {
	case got := <-gotCh:
		if got != ans2 {
			t.Fatalf("expected %q, got %q", ans2, got)
		}
	case <-time.After(1500 * time.Millisecond):
		t.Fatalf("timed out waiting for fresh answer tied to offer2")
	}

	host.CancelOffer(room)
}
