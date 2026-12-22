package tunnel

import (
	"context"
	"errors"
	"net"
	"sync"
	"time"

	"github.com/GuilhermePSF/p2p/internal/logger"
	"github.com/GuilhermePSF/p2p/internal/metrics"
	"github.com/pion/webrtc/v4"
)

const (
	pipeBufferSize         = 16 * 1024   // 16 KB chunk size optimal for low latency and standard SCTP buffers
	maxDataChannelBuffered = 1024 * 1024 // 1 MB buffer threshold for flow control
	msgQueueCapacity       = 1024        // 16 MB queue capacity to decouple SCTP read loop from TCP write
)

// bufferPool reuses byte slices to avoid allocations during streaming.
var bufferPool = sync.Pool{
	New: func() any {
		b := make([]byte, pipeBufferSize)
		return &b
	},
}

// TuneTCPConn disables Nagle (TCP_NODELAY), enlarges buffers, and enables keep-alive.
func TuneTCPConn(conn net.Conn) {
	tcp, ok := conn.(*net.TCPConn)
	if !ok {
		return
	}
	logIfErr := func(op string, err error) {
		if err != nil {
			logger.DefaultLogger.Debug("TCP tune %s: %v", op, err)
		}
	}
	logIfErr("SetNoDelay", tcp.SetNoDelay(true))
	logIfErr("SetKeepAlive", tcp.SetKeepAlive(true))
	logIfErr("SetKeepAlivePeriod", tcp.SetKeepAlivePeriod(15*time.Second))
	logIfErr("SetReadBuffer", tcp.SetReadBuffer(64*1024))
	logIfErr("SetWriteBuffer", tcp.SetWriteBuffer(64*1024))
}

// PipeDataChannelWithInitial writes pre-buffered initial packets to tcpConn before streaming bidirectionally.
func PipeDataChannelWithInitial(ctx context.Context, tcpConn net.Conn, dc *webrtc.DataChannel, stats *metrics.StatsTracker, isUpstream bool, initialPackets [][]byte) {
	TuneTCPConn(tcpConn)

	var closeOnce sync.Once
	closeBoth := func() {
		closeOnce.Do(func() {
			if err := tcpConn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
				logger.DefaultLogger.Debug("Pipe close TCP: %v", err)
			}
			if err := dc.Close(); err != nil {
				logger.DefaultLogger.Debug("Pipe close DataChannel: %v", err)
			}
		})
	}
	defer closeBoth()

	if !flushInitialPackets(tcpConn, stats, isUpstream, initialPackets) {
		return
	}

	closeDataCh, drainDone := startDCToTCPPipe(ctx, tcpConn, dc, stats, isUpstream, closeBoth)

	// After DataChannel closes and FIN is sent, give the local TCP client up to 10s to finish reading.
	go func() {
		select {
		case <-drainDone:
			if err := tcpConn.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil && !errors.Is(err, net.ErrClosed) {
				logger.DefaultLogger.Debug("Pipe SetReadDeadline: %v", err)
			}
		case <-ctx.Done():
		}
	}()

	pipeTCPToDC(ctx, tcpConn, dc, stats, isUpstream, closeDataCh)
}

func flushInitialPackets(tcpConn net.Conn, stats *metrics.StatsTracker, isUpstream bool, packets [][]byte) bool {
	for _, pkt := range packets {
		if len(pkt) == 0 {
			continue
		}
		n, err := tcpConn.Write(pkt)
		if err != nil {
			return false
		}
		recordBytes(stats, !isUpstream, n)
	}
	return true
}

func startDCToTCPPipe(ctx context.Context, tcpConn net.Conn, dc *webrtc.DataChannel, stats *metrics.StatsTracker, isUpstream bool, closeBoth func()) (closeDataCh func(), drainDone <-chan struct{}) {
	dataCh := make(chan []byte, msgQueueCapacity)
	stopCh := make(chan struct{})
	var (
		dataChOnce sync.Once
		dataChMu   sync.Mutex
		closedCh   bool
	)
	closeDataCh = func() {
		dataChOnce.Do(func() {
			close(stopCh)
			dataChMu.Lock()
			closedCh = true
			close(dataCh)
			dataChMu.Unlock()
		})
	}

	dc.OnMessage(func(msg webrtc.DataChannelMessage) {
		if len(msg.Data) == 0 {
			return
		}
		dataCopy := make([]byte, len(msg.Data))
		copy(dataCopy, msg.Data)
		enqueueDCMessage(ctx, dataCh, stopCh, &dataChMu, &closedCh, dataCopy, closeBoth)
	})
	dc.OnClose(closeDataCh)
	dc.OnError(func(error) { closeBoth() })

	done := make(chan struct{})
	go drainDCToTCP(ctx, tcpConn, dataCh, stats, isUpstream, closeBoth, done)
	return closeDataCh, done
}

func enqueueDCMessage(ctx context.Context, dataCh chan []byte, stopCh <-chan struct{}, mu *sync.Mutex, closed *bool, data []byte, closeBoth func()) {
	mu.Lock()
	defer mu.Unlock()
	if *closed {
		return
	}
	// Prefer immediate enqueue so a concurrent close(stopCh) never randomly drops a trailing packet (e.g. HTTP 502).
	select {
	case dataCh <- data:
		return
	default:
	}

	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	select {
	case dataCh <- data:
	case <-stopCh:
	case <-ctx.Done():
	case <-timer.C:
		closeBoth()
	}
}

func drainDCToTCP(ctx context.Context, tcpConn net.Conn, dataCh <-chan []byte, stats *metrics.StatsTracker, isUpstream bool, closeBoth func(), done chan<- struct{}) {
	defer close(done)
	for {
		select {
		case <-ctx.Done():
			closeBoth()
			return
		case data, ok := <-dataCh:
			if !ok {
				if tcp, ok := tcpConn.(*net.TCPConn); ok {
					if err := tcp.CloseWrite(); err != nil && !errors.Is(err, net.ErrClosed) {
						logger.DefaultLogger.Debug("Pipe CloseWrite: %v", err)
					}
				}
				return
			}
			n, err := tcpConn.Write(data)
			if err != nil {
				closeBoth()
				return
			}
			recordBytes(stats, !isUpstream, n)
		}
	}
}

func pipeTCPToDC(ctx context.Context, tcpConn net.Conn, dc *webrtc.DataChannel, stats *metrics.StatsTracker, isUpstream bool, closeDataCh func()) {
	var bufPtr *[]byte
	if p, ok := bufferPool.Get().(*[]byte); ok {
		bufPtr = p
		defer bufferPool.Put(bufPtr)
	} else {
		b := make([]byte, pipeBufferSize)
		bufPtr = &b
	}
	buf := *bufPtr

	for ctx.Err() == nil {
		if dc.BufferedAmount() > maxDataChannelBuffered {
			time.Sleep(2 * time.Millisecond)
			continue
		}
		n, err := tcpConn.Read(buf)
		if n > 0 {
			if sendErr := dc.Send(buf[:n]); sendErr != nil {
				closeDataCh()
				return
			}
			recordBytes(stats, isUpstream, n)
		}
		if err != nil {
			return
		}
	}
}

func recordBytes(stats *metrics.StatsTracker, upstream bool, n int) {
	if stats == nil {
		return
	}
	if upstream {
		stats.AddUpstream(n)
	} else {
		stats.AddDownstream(n)
	}
}
