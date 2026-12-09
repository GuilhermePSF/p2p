package tunnel

import (
	"context"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/webrtc/v4"
	"github.com/GuilhermePSF/p2p/internal/metrics"
)

const (
	pipeBufferSize         = 16 * 1024   // 16 KB chunk size optimal for low latency and standard SCTP buffers
	maxDataChannelBuffered = 1024 * 1024 // 1 MB buffer threshold for flow control
	msgQueueCapacity       = 1024        // 16 MB queue capacity to decouple SCTP read loop from TCP write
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
func PipeDataChannel(ctx context.Context, tcpConn net.Conn, dc *webrtc.DataChannel, stats *metrics.StatsTracker, isUpstream bool) {
	PipeDataChannelWithInitial(ctx, tcpConn, dc, stats, isUpstream, nil)
}

// PipeDataChannelWithInitial writes pre-buffered initial packets to tcpConn before streaming bidirectionally.
// This prevents dropping packets that arrived during channel establishment or local socket dialing.
func PipeDataChannelWithInitial(ctx context.Context, tcpConn net.Conn, dc *webrtc.DataChannel, stats *metrics.StatsTracker, isUpstream bool, initialPackets [][]byte) {
	TuneTCPConn(tcpConn)

	var closeOnce sync.Once
	closeBoth := func() {
		closeOnce.Do(func() {
			_ = tcpConn.Close()
			_ = dc.Close()
		})
	}
	defer closeBoth()

	// 1. Flush any pre-buffered packets received before the TCP socket was ready
	for _, pkt := range initialPackets {
		if len(pkt) == 0 {
			continue
		}
		n, err := tcpConn.Write(pkt)
		if err != nil {
			return
		}
		if stats != nil {
			if isUpstream {
				stats.AddDownstream(n)
			} else {
				stats.AddUpstream(n)
			}
		}
	}

	// 2. Decouple DataChannel OnMessage from TCP Write using a buffered channel.
	// This ensures that slow or blocking TCP writes NEVER stall Pion's SCTP read loop.
	dataCh := make(chan []byte, msgQueueCapacity)
	var (
		dataChClosed atomic.Bool
		dataChOnce   sync.Once
		dataChMu     sync.Mutex
	)
	closeDataCh := func() {
		dataChMu.Lock()
		dataChOnce.Do(func() {
			dataChClosed.Store(true)
			close(dataCh)
		})
		dataChMu.Unlock()
	}

	dc.OnMessage(func(msg webrtc.DataChannelMessage) {
		if len(msg.Data) == 0 {
			return
		}
		dataCopy := make([]byte, len(msg.Data))
		copy(dataCopy, msg.Data)

		defer func() {
			_ = recover() // Catch rare send on closed channel if closed concurrently
		}()

		dataChMu.Lock()
		if dataChClosed.Load() {
			dataChMu.Unlock()
			return
		}

		select {
		case dataCh <- dataCopy:
		case <-ctx.Done():
		case <-time.After(3 * time.Second):
			// If local TCP socket has been completely frozen for 3 seconds,
			// the connection is hung. Close cleanly rather than corrupting the stream.
			closeBoth()
		}
		dataChMu.Unlock()
	})

	dc.OnClose(func() {
		// When the remote DataChannel closes, gracefully drain all queued packets
		// to the TCP socket before closing, avoiding TCP RST.
		closeDataCh()
	})
	dc.OnError(func(err error) {
		closeBoth()
	})

	// Goroutine: dataCh -> TCP Socket (DataChannel to TCP drainer)
	drainDone := make(chan struct{})
	go func() {
		defer close(drainDone)
		for {
			select {
			case <-ctx.Done():
				closeBoth()
				return
			case data, ok := <-dataCh:
				if !ok {
					// All DataChannel packets have been flushed to TCP!
					// Half-close the TCP write direction (sends FIN to local client).
					// This allows clients (like curl or game clients) to read all EOF bytes cleanly
					// without triggering a TCP RST (curl error 56).
					if tcp, ok := tcpConn.(*net.TCPConn); ok {
						_ = tcp.CloseWrite()
					}
					return
				}
				n, err := tcpConn.Write(data)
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
			}
		}
	}()

	// Watchdog: after DataChannel closes and FIN is sent, give local TCP client up to 10s
	// to finish reading response and close its socket.
	go func() {
		select {
		case <-drainDone:
			_ = tcpConn.SetReadDeadline(time.Now().Add(10 * time.Second))
		case <-ctx.Done():
		}
	}()

	// 3. TCP Socket -> DataChannel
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
				closeDataCh()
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
