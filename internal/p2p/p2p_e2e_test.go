package p2p

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"testing"
	"time"

	"playp2p/internal/logger"
)

func startMockTCPEcho(t *testing.T) (net.Listener, int) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen mock: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_, _ = io.Copy(c, c)
			}(conn)
		}
	}()
	return ln, port
}

func getFreePort(t *testing.T) int {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("free port: %v", err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func TestP2PEndToEnd(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	testLogger := logger.NewLogger(50)

	// 1. Mock Game Server (Echo)
	mockLn, gamePort := startMockTCPEcho(t)
	defer mockLn.Close()

	// 2. Host Peer
	host := NewHostPeer(HostConfig{
		GamePort: gamePort,
		Logger:   testLogger,
	})
	defer host.Close()

	offerToken, err := host.Init(ctx)
	if err != nil {
		t.Fatalf("host init: %v", err)
	}

	// 3. Client Peer
	clientPort := getFreePort(t)
	client := NewClientPeer(ClientConfig{
		LocalPort:  clientPort,
		OfferToken: offerToken,
		Logger:     testLogger,
	})
	defer client.Close()

	answerToken, err := client.Init(ctx)
	if err != nil {
		t.Fatalf("client init: %v", err)
	}

	// 4. Complete Signaling
	if err := host.ConnectRemoteAnswer(answerToken); err != nil {
		t.Fatalf("host connect answer: %v", err)
	}

	// Wait for P2P connection to settle
	time.Sleep(300 * time.Millisecond)

	// 5. Connect local TCP game client to Client Peer's loopback port
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", clientPort), 3*time.Second)
	if err != nil {
		t.Fatalf("dial client loopback: %v", err)
	}
	defer conn.Close()

	// Wait for DataChannel to establish and open
	time.Sleep(300 * time.Millisecond)

	payload := []byte("Minecraft-P2P-Direct-Packet-0123456789")
	_, err = conn.Write(payload)
	if err != nil {
		t.Fatalf("write payload: %v", err)
	}

	reply := make([]byte, len(payload))
	_, err = io.ReadFull(conn, reply)
	if err != nil {
		t.Fatalf("read reply: %v", err)
	}

	if !bytes.Equal(reply, payload) {
		t.Fatalf("expected '%s', got '%s'", payload, reply)
	}

	// 6. Verify stats
	hostSnap := host.Stats().Snapshot()
	clientSnap := client.Stats().Snapshot()

	if hostSnap.TotalConns == 0 {
		t.Errorf("expected host total conns > 0, got %d", hostSnap.TotalConns)
	}
	if clientSnap.TotalConns == 0 {
		t.Errorf("expected client total conns > 0, got %d", clientSnap.TotalConns)
	}
}
