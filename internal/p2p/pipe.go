package p2p

import (
	"context"
	"net"
	"sync"
	"time"

	"github.com/pion/webrtc/v4"
)

const (
	pipeBufferSize        = 32 * 1024 // 32 KB chunk size
	maxDataChannelBuffered = 1024 * 1024 // 1 MB buffer threshold for flow control
)

// bufferPool reuses byte slices to achieve zero allocations during data streaming.
var bufferPool = sync.Pool{
	New: func() any {
		b := make([]byte, pipeBufferSize)
		return &b
	},
}

// TuneTCPConn sets performance socket options: disables Nagle algorithm (TCP_NODELAY),
// enlarges socket buffers, and enables keep-alive.
func TuneTCPConn(conn net.Conn) {
	if tcp, ok := conn.(*net.TCPConn); ok {
		_ = tcp.SetNoDelay(true) // Crucial for low-latency gaming
		_ = tcp.SetKeepAlive(true)
		_ = tcp.SetKeepAlivePeriod(15 * time.Second)
		_ = tcp.SetReadBuffer(64 * 1024)
		_ = tcp.SetWriteBuffer(64 * 1024)
	}
}

// PipeDataChannel connects a local TCP connection and a WebRTC DataChannel bidirectionally.
// It blocks until the context is canceled or either side closes.
func PipeDataChannel(ctx context.Context, tcpConn net.Conn, dc *webrtc.DataChannel, stats *StatsTracker, isUpstream bool) {
	TuneTCPConn(tcpConn)

	var closeOnce sync.Once
	closeBoth := func() {
		closeOnce.Do(func() {
			_ = tcpConn.Close()
			_ = dc.Close()
		})
	}
	defer closeBoth()

	// 1. DataChannel -> TCP
	dc.OnMessage(func(msg webrtc.DataChannelMessage) {
		n, err := tcpConn.Write(msg.Data)
		if err != nil {
			closeBoth()
			return
		}
		if stats != nil {
			if isUpstream {
				stats.AddDownstream(n)
			} else {
				stats.AddUpstream(n)
			}
		}
	})

	dc.OnClose(func() {
		closeBoth()
	})

	// 2. TCP -> DataChannel
	bufPtr := bufferPool.Get().(*[]byte)
	buf := *bufPtr
	defer bufferPool.Put(bufPtr)

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		// Simple flow control: if DataChannel internal buffer is too full, wait briefly
		if dc.BufferedAmount() > maxDataChannelBuffered {
			time.Sleep(2 * time.Millisecond)
			continue
		}

		n, err := tcpConn.Read(buf)
		if n > 0 {
			sendErr := dc.Send(buf[:n])
			if sendErr != nil {
				return
			}
			if stats != nil {
				if isUpstream {
					stats.AddUpstream(n)
				} else {
					stats.AddDownstream(n)
				}
			}
		}
		if err != nil {
			return
		}
	}
}
