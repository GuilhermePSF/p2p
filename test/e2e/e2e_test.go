package e2e_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"io"
	"net"
	"testing"
	"time"

	"github.com/GuilhermePSF/p2p/internal/logger"
	"github.com/GuilhermePSF/p2p/internal/tunnel"
)

// startMockTCPEcho starts a TCP echo server to emulate a game server like Minecraft.
func startMockTCPEcho(t *testing.T) (ln net.Listener, port int) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen mock game server: %v", err)
	}
	port = ln.Addr().(*net.TCPAddr).Port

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
		t.Fatalf("get free port: %v", err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func TestP2PEndToEnd(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	testLogger := logger.NewLogger(50)

	// 1. Start Mock Game Server (Echo)
	mockLn, gamePort := startMockTCPEcho(t)
	defer mockLn.Close()

	// 2. Start Host Peer
	host := tunnel.NewHostPeer(tunnel.HostConfig{
		TargetPort: gamePort,
		Logger:     testLogger,
	})
	defer host.Close()

	offerToken, err := host.Init(ctx)
	if err != nil {
		t.Fatalf("host init failed: %v", err)
	}

	// 3. Start Client Peer
	clientPort := getFreePort(t)
	client := tunnel.NewClientPeer(tunnel.ClientConfig{
		LocalPort:  clientPort,
		OfferToken: offerToken,
		Logger:     testLogger,
	})
	defer client.Close()

	answerToken, err := client.Init(ctx)
	if err != nil {
		t.Fatalf("client init failed: %v", err)
	}

	// 4. Complete Signaling Handshake
	if err := host.ConnectRemoteAnswer(answerToken); err != nil {
		t.Fatalf("host connect answer failed: %v", err)
	}

	// Wait for WebRTC connection to reach connected state
	time.Sleep(300 * time.Millisecond)

	// 5. Connect local TCP game client to Client Peer loopback
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", clientPort), 3*time.Second)
	if err != nil {
		t.Fatalf("dial client loopback: %v", err)
	}
	defer conn.Close()

	// Wait for DataChannel handshake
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
		t.Fatalf("expected echo %q, got %q", payload, reply)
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

func TestP2P_InitialHandshakeNoDrop(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	testLogger := logger.NewLogger(50)

	// 1. Mock Game Server with slight delay to test packet pre-buffering
	mockLn, gamePort := startMockTCPEcho(t)
	defer mockLn.Close()

	// 2. Start Host
	host := tunnel.NewHostPeer(tunnel.HostConfig{
		TargetPort: gamePort,
		Logger:     testLogger,
	})
	defer host.Close()

	offerToken, err := host.Init(ctx)
	if err != nil {
		t.Fatalf("host init failed: %v", err)
	}

	// 3. Start Client
	clientPort := getFreePort(t)
	client := tunnel.NewClientPeer(tunnel.ClientConfig{
		LocalPort:  clientPort,
		OfferToken: offerToken,
		Logger:     testLogger,
	})
	defer client.Close()

	answerToken, err := client.Init(ctx)
	if err != nil {
		t.Fatalf("client init failed: %v", err)
	}

	if err := host.ConnectRemoteAnswer(answerToken); err != nil {
		t.Fatalf("host connect answer failed: %v", err)
	}

	time.Sleep(800 * time.Millisecond)

	// Connect TCP socket and IMMEDIATELY write handshake payload without sleeping
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", clientPort), 5*time.Second)
	if err != nil {
		t.Fatalf("dial loopback: %v", err)
	}
	defer conn.Close()

	handshakePayload := []byte("HANDSHAKE_PACKET_MUST_NOT_BE_DROPPED")
	if _, err := conn.Write(handshakePayload); err != nil {
		t.Fatalf("write handshake: %v", err)
	}

	reply := make([]byte, len(handshakePayload))
	if _, err := io.ReadFull(conn, reply); err != nil {
		t.Fatalf("read reply: %v", err)
	}

	if !bytes.Equal(reply, handshakePayload) {
		t.Fatalf("expected echo %q, got %q", handshakePayload, reply)
	}
}

func TestP2P_MultipleSequentialSockets(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	testLogger := logger.NewLogger(50)

	mockLn, gamePort := startMockTCPEcho(t)
	defer mockLn.Close()

	host := tunnel.NewHostPeer(tunnel.HostConfig{
		TargetPort: gamePort,
		Logger:     testLogger,
	})
	defer host.Close()

	offerToken, err := host.Init(ctx)
	if err != nil {
		t.Fatalf("host init: %v", err)
	}

	clientPort := getFreePort(t)
	client := tunnel.NewClientPeer(tunnel.ClientConfig{
		LocalPort:  clientPort,
		OfferToken: offerToken,
		Logger:     testLogger,
	})
	defer client.Close()

	answerToken, err := client.Init(ctx)
	if err != nil {
		t.Fatalf("client init: %v", err)
	}

	if err := host.ConnectRemoteAnswer(answerToken); err != nil {
		t.Fatalf("connect answer: %v", err)
	}

	time.Sleep(300 * time.Millisecond)

	// Stream 1 (simulating server list ping)
	conn1, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", clientPort), 3*time.Second)
	if err != nil {
		t.Fatalf("dial stream 1: %v", err)
	}
	pingPayload := []byte("PING_MOTD")
	_, _ = conn1.Write(pingPayload)
	buf1 := make([]byte, len(pingPayload))
	_, _ = io.ReadFull(conn1, buf1)
	_ = conn1.Close()

	time.Sleep(100 * time.Millisecond)

	// Stream 2 (simulating actual player game join)
	conn2, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", clientPort), 3*time.Second)
	if err != nil {
		t.Fatalf("dial stream 2: %v", err)
	}
	defer conn2.Close()

	gamePayload := []byte("LOGIN_GAME_STREAM_DATA")
	if _, err := conn2.Write(gamePayload); err != nil {
		t.Fatalf("write game payload: %v", err)
	}
	buf2 := make([]byte, len(gamePayload))
	if _, err := io.ReadFull(conn2, buf2); err != nil {
		t.Fatalf("read game reply: %v", err)
	}

	if !bytes.Equal(buf2, gamePayload) {
		t.Fatalf("expected echo %q, got %q", gamePayload, buf2)
	}
}

func TestP2P_LargeDataStreamIntegrity(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	testLogger := logger.NewLogger(50)

	mockLn, gamePort := startMockTCPEcho(t)
	defer mockLn.Close()

	host := tunnel.NewHostPeer(tunnel.HostConfig{
		TargetPort: gamePort,
		Logger:     testLogger,
	})
	defer host.Close()

	offerToken, err := host.Init(ctx)
	if err != nil {
		t.Fatalf("host init: %v", err)
	}

	clientPort := getFreePort(t)
	client := tunnel.NewClientPeer(tunnel.ClientConfig{
		LocalPort:  clientPort,
		OfferToken: offerToken,
		Logger:     testLogger,
	})
	defer client.Close()

	answerToken, err := client.Init(ctx)
	if err != nil {
		t.Fatalf("client init: %v", err)
	}

	if err := host.ConnectRemoteAnswer(answerToken); err != nil {
		t.Fatalf("connect answer: %v", err)
	}

	time.Sleep(300 * time.Millisecond)

	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", clientPort), 3*time.Second)
	if err != nil {
		t.Fatalf("dial client: %v", err)
	}
	defer conn.Close()

	// Generate 3 MB of random payload data
	payloadSize := 3 * 1024 * 1024
	sendData := make([]byte, payloadSize)
	if _, err := io.ReadFull(rand.Reader, sendData); err != nil {
		t.Fatalf("generate random payload: %v", err)
	}
	sendHash := sha256.Sum256(sendData)

	recvData := make([]byte, payloadSize)
	recvErrChan := make(chan error, 1)

	// Read echoed data concurrently
	go func() {
		_, err := io.ReadFull(conn, recvData)
		recvErrChan <- err
	}()

	// Write data in realistic 32 KB chunks
	chunkSize := 32 * 1024
	for offset := 0; offset < payloadSize; offset += chunkSize {
		end := offset + chunkSize
		if end > payloadSize {
			end = payloadSize
		}
		if _, err := conn.Write(sendData[offset:end]); err != nil {
			t.Fatalf("write payload chunk at %d: %v", offset, err)
		}
	}

	select {
	case err := <-recvErrChan:
		if err != nil {
			t.Fatalf("read full echoed stream failed: %v", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("timeout waiting for 3 MB stream echo")
	}

	recvHash := sha256.Sum256(recvData)
	if sendHash != recvHash {
		t.Fatalf("Stream corrupted! Sent SHA-256 %x, received SHA-256 %x", sendHash, recvHash)
	}
}

func TestP2P_HTTPProtocolGracefulDrainage(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	testLogger := logger.NewLogger(50)

	// 1. Mock HTTP Server (emulating python3 -m http.server behavior)
	httpLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen mock http server: %v", err)
	}
	defer httpLn.Close()
	httpPort := httpLn.Addr().(*net.TCPAddr).Port

	go func() {
		for {
			conn, err := httpLn.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				buf := make([]byte, 1024)
				_, _ = c.Read(buf) // Read request
				resp := "HTTP/1.0 200 OK\r\nServer: SimpleHTTP/0.6\r\nContent-Type: text/plain\r\nContent-Length: 12\r\nConnection: close\r\n\r\nHello World!"
				_, _ = c.Write([]byte(resp))
				// Server closes connection immediately upon finishing response
			}(conn)
		}
	}()

	// 2. Start Host Peer
	host := tunnel.NewHostPeer(tunnel.HostConfig{
		TargetPort: httpPort,
		Logger:     testLogger,
	})
	defer host.Close()

	offerToken, err := host.Init(ctx)
	if err != nil {
		t.Fatalf("host init failed: %v", err)
	}

	// 3. Start Client Peer
	clientPort := getFreePort(t)
	client := tunnel.NewClientPeer(tunnel.ClientConfig{
		LocalPort:  clientPort,
		OfferToken: offerToken,
		Logger:     testLogger,
	})
	defer client.Close()

	answerToken, err := client.Init(ctx)
	if err != nil {
		t.Fatalf("client init failed: %v", err)
	}

	if err := host.ConnectRemoteAnswer(answerToken); err != nil {
		t.Fatalf("host connect answer failed: %v", err)
	}

	time.Sleep(300 * time.Millisecond)

	// 4. Client sends HTTP GET request through local loopback port
	clientConn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", clientPort), 3*time.Second)
	if err != nil {
		t.Fatalf("dial client loopback: %v", err)
	}
	defer clientConn.Close()

	req := "GET / HTTP/1.1\r\nHost: 127.0.0.1\r\nUser-Agent: curl/7.88.1\r\nAccept: */*\r\n\r\n"
	if _, err := clientConn.Write([]byte(req)); err != nil {
		t.Fatalf("write HTTP request: %v", err)
	}

	// Read full response until EOF
	respBytes, err := io.ReadAll(clientConn)
	if err != nil {
		t.Fatalf("io.ReadAll returned error (expected clean EOF, possible connection reset): %v", err)
	}

	respStr := string(respBytes)
	if !bytes.Contains(respBytes, []byte("HTTP/1.0 200 OK")) {
		t.Fatalf("response missing HTTP 200 OK headers, got: %q", respStr)
	}
	if !bytes.Contains(respBytes, []byte("Hello World!")) {
		t.Fatalf("response missing body, got: %q", respStr)
	}
}

func TestP2P_DuplicateAnswerIdempotency(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	testLogger := logger.NewLogger(50)
	mockLn, gamePort := startMockTCPEcho(t)
	defer mockLn.Close()

	host := tunnel.NewHostPeer(tunnel.HostConfig{
		TargetPort: gamePort,
		Logger:     testLogger,
	})
	defer host.Close()

	offerToken, err := host.Init(ctx)
	if err != nil {
		t.Fatalf("host init failed: %v", err)
	}

	clientPort := getFreePort(t)
	client := tunnel.NewClientPeer(tunnel.ClientConfig{
		LocalPort:  clientPort,
		OfferToken: offerToken,
		Logger:     testLogger,
	})
	defer client.Close()

	answerToken, err := client.Init(ctx)
	if err != nil {
		t.Fatalf("client init failed: %v", err)
	}

	// 1. Initial answer application
	if err := host.ConnectRemoteAnswer(answerToken); err != nil {
		t.Fatalf("initial connect answer failed: %v", err)
	}

	time.Sleep(300 * time.Millisecond)

	// 2. Duplicate answer application (simulating pubsub repeated polling)
	// Must succeed idempotently without error or reset
	for i := 0; i < 3; i++ {
		if err := host.ConnectRemoteAnswer(answerToken); err != nil {
			t.Fatalf("duplicate answer iteration %d failed: %v", i, err)
		}
	}

	// 3. Verify tunnel is still fully alive and echo works
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", clientPort), 3*time.Second)
	if err != nil {
		t.Fatalf("dial after duplicate answers: %v", err)
	}
	defer conn.Close()

	payload := []byte("IDEMPOTENT_HANDSHAKE_TEST")
	if _, err := conn.Write(payload); err != nil {
		t.Fatalf("write payload: %v", err)
	}

	reply := make([]byte, len(payload))
	if _, err := io.ReadFull(conn, reply); err != nil {
		t.Fatalf("read echo reply: %v", err)
	}
	if !bytes.Equal(reply, payload) {
		t.Fatalf("expected echo %q, got %q", payload, reply)
	}
}

func TestP2P_OfflineTargetPort502Gateway(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	testLogger := logger.NewLogger(50)

	// Find an unused port that definitely has no listener
	unusedPort := getFreePort(t)

	host := tunnel.NewHostPeer(tunnel.HostConfig{
		TargetPort: unusedPort,
		Logger:     testLogger,
	})
	defer host.Close()

	offerToken, err := host.Init(ctx)
	if err != nil {
		t.Fatalf("host init failed: %v", err)
	}

	clientPort := getFreePort(t)
	client := tunnel.NewClientPeer(tunnel.ClientConfig{
		LocalPort:  clientPort,
		OfferToken: offerToken,
		Logger:     testLogger,
	})
	defer client.Close()

	answerToken, err := client.Init(ctx)
	if err != nil {
		t.Fatalf("client init failed: %v", err)
	}

	if err := host.ConnectRemoteAnswer(answerToken); err != nil {
		t.Fatalf("host connect answer failed: %v", err)
	}

	time.Sleep(300 * time.Millisecond)

	// Client sends HTTP GET request to offline target port
	clientConn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", clientPort), 3*time.Second)
	if err != nil {
		t.Fatalf("dial client loopback: %v", err)
	}
	defer clientConn.Close()

	req := "GET / HTTP/1.1\r\nHost: 127.0.0.1\r\nUser-Agent: curl/7.88.1\r\n\r\n"
	if _, err := clientConn.Write([]byte(req)); err != nil {
		t.Fatalf("write HTTP request: %v", err)
	}

	// Read full response until EOF
	respBytes, err := io.ReadAll(clientConn)
	if err != nil {
		t.Fatalf("io.ReadAll failed on offline target port: %v", err)
	}

	respStr := string(respBytes)
	if !bytes.Contains(respBytes, []byte("502 Bad Gateway")) {
		t.Fatalf("expected 502 Bad Gateway, got: %q", respStr)
	}
	if !bytes.Contains(respBytes, []byte("Cannot connect to local target port")) {
		t.Fatalf("expected explanatory error message, got: %q", respStr)
	}
}
