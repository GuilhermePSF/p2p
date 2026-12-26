package tunnel

import (
	"context"
	"sync"
	"time"

	"github.com/GuilhermePSF/p2p/internal/logger"
	"github.com/GuilhermePSF/p2p/internal/metrics"
	"github.com/pion/webrtc/v4"
)

// TunnelPeer represents a WebRTC tunnel peer (either Host or Client).
type TunnelPeer interface {
	Init(ctx context.Context) (string, error)
	Stats() *metrics.StatsTracker
	Close() error
}

// HostConfig defines parameters for hosting a tunnel.
type HostConfig struct {
	TargetPort      int
	Logger          *logger.Logger
	OnConnect       func()
	OnDisconnect    func()
	OnTargetRefused func(port int, err error)
}

// ClientConfig defines parameters for joining a tunnel.
type ClientConfig struct {
	LocalPort    int
	OfferToken   string
	Logger       *logger.Logger
	OnConnect    func()
	OnDisconnect func()
}

// monitorConnectionState wires ICE/PeerConnection telemetry and terminal lifecycle callbacks.
// "Disconnected" is treated as transient (ICE commonly self-heals); only Failed/Closed are terminal.
func monitorConnectionState(session *Session, stats *metrics.StatsTracker, log *logger.Logger, onConnect, onDisconnect func()) {
	session.OnStateChange(func(state webrtc.PeerConnectionState) {
		log.P2P("P2P Connection State: %s", state.String())
		stats.SetStatus(state.String())
		switch state {
		case webrtc.PeerConnectionStateConnected:
			if onConnect != nil {
				onConnect()
			}
		case webrtc.PeerConnectionStateFailed:
			log.Warn("P2P hole punching failed. Check firewall or router NAT settings.")
			if onDisconnect != nil {
				onDisconnect()
			}
		case webrtc.PeerConnectionStateClosed:
			if onDisconnect != nil {
				onDisconnect()
			}
		case webrtc.PeerConnectionStateUnknown,
			webrtc.PeerConnectionStateNew,
			webrtc.PeerConnectionStateConnecting,
			webrtc.PeerConnectionStateDisconnected:
			// Transient or initial states; wait for Connected or terminal Failed/Closed.
		}
	})
}

// earlyBuffer captures packets arriving on a DataChannel before its TCP socket is ready to pipe.
type earlyBuffer struct {
	mu   sync.Mutex
	ch   chan []byte
	open bool
}

func newEarlyBuffer(dc *webrtc.DataChannel, onFull func()) *earlyBuffer {
	eb := &earlyBuffer{ch: make(chan []byte, 256), open: true}
	dc.OnMessage(func(msg webrtc.DataChannelMessage) {
		dataCopy := make([]byte, len(msg.Data))
		copy(dataCopy, msg.Data)
		eb.mu.Lock()
		if !eb.open {
			eb.mu.Unlock()
			return
		}
		select {
		case eb.ch <- dataCopy:
		default:
			eb.mu.Unlock()
			if onFull != nil {
				onFull()
			}
			return
		}
		eb.mu.Unlock()
	})
	return eb
}

func (eb *earlyBuffer) drain() [][]byte {
	eb.mu.Lock()
	eb.open = false
	eb.mu.Unlock()
	var out [][]byte
	for {
		select {
		case b := <-eb.ch:
			out = append(out, b)
		default:
			return out
		}
	}
}

// drainWaitFirst returns buffered packets, waiting up to timeout for the first packet
// if none has arrived yet (so slow/remote HTTP requests still receive a 502 response).
func (eb *earlyBuffer) drainWaitFirst(timeout time.Duration) [][]byte {
	select {
	case b := <-eb.ch:
		return append([][]byte{b}, eb.drain()...)
	default:
	}
	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case b := <-eb.ch:
		return append([][]byte{b}, eb.drain()...)
	case <-t.C:
		return eb.drain()
	}
}
