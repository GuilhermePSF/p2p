package tunnel_test

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/GuilhermePSF/p2p/internal/metrics"
	"github.com/GuilhermePSF/p2p/internal/tunnel"
)

func TestTuneTCPConn(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := ln.Accept()
		if err == nil {
			tunnel.TuneTCPConn(conn)
			_ = conn.Close()
		}
	}()

	client, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	tunnel.TuneTCPConn(client)
	_ = client.Close()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for TCP tuning")
	}
}

func TestStatsTracker_Integration(t *testing.T) {
	st := metrics.NewStatsTracker()
	st.AddUpstream(1024)
	st.AddDownstream(2048)
	st.ConnOpened()

	snap := st.Snapshot()
	if snap.UpstreamBytes != 1024 || snap.DownstreamBytes != 2048 {
		t.Fatalf("unexpected byte counters: up=%d, down=%d", snap.UpstreamBytes, snap.DownstreamBytes)
	}
	if snap.ActiveConns != 1 || snap.TotalConns != 1 {
		t.Fatalf("unexpected conn counters: active=%d, total=%d", snap.ActiveConns, snap.TotalConns)
	}

	st.ConnClosed()
	snap = st.Snapshot()
	if snap.ActiveConns != 0 {
		t.Fatalf("expected active conns 0, got %d", snap.ActiveConns)
	}

	st.ResetCounters()
	snap = st.Snapshot()
	if snap.UpstreamBytes != 0 || snap.DownstreamBytes != 0 {
		t.Fatalf("expected counters reset to 0")
	}
}

func TestTunnelPeer_Lifecycle(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	hp := tunnel.NewHostPeer(tunnel.HostConfig{TargetPort: 25565})
	defer hp.Close()

	token, err := hp.Init(ctx)
	if err != nil {
		t.Fatalf("host init failed: %v", err)
	}
	if len(token) == 0 {
		t.Fatal("expected non-empty offer token")
	}

	// Verify stats tracker is available
	if hp.Stats() == nil {
		t.Fatal("expected non-nil stats tracker")
	}
}
