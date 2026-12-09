package tunnel

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/webrtc/v4"
	"github.com/GuilhermePSF/p2p/internal/metrics"
)

const (
	// HeartbeatInterval is the cadence between RTT ping requests.
	HeartbeatInterval = 2 * time.Second
	// HeartbeatTimeout is the threshold after which a peer is declared unresponsive (3 missed heartbeats).
	HeartbeatTimeout = 6 * time.Second
	pingPrefix       = "PING:"
	pongPrefix       = "PONG:"
)

// StartHeartbeat initiates periodic RTT ping measurements over a dedicated control DataChannel.
func StartHeartbeat(ctx context.Context, dc *webrtc.DataChannel, stats *metrics.StatsTracker) {
	StartHeartbeatWithTimeout(ctx, dc, stats, nil)
}

// StartHeartbeatWithTimeout initiates periodic RTT ping measurements with a deadman timeout callback.
func StartHeartbeatWithTimeout(ctx context.Context, dc *webrtc.DataChannel, stats *metrics.StatsTracker, onTimeout func()) {
	ticker := time.NewTicker(HeartbeatInterval)
	defer ticker.Stop()

	var lastPongNano atomic.Int64
	lastPongNano.Store(time.Now().UnixNano())
	var timeoutFired atomic.Bool
	var pongMu sync.Mutex

	dc.OnMessage(func(msg webrtc.DataChannelMessage) {
		text := string(msg.Data)
		if strings.HasPrefix(text, pingPrefix) {
			// Reply with echo timestamp
			_ = dc.SendText(pongPrefix + text[len(pingPrefix):])
		} else if strings.HasPrefix(text, pongPrefix) {
			var sentUnix int64
			_, _ = fmt.Sscanf(text[len(pongPrefix):], "%d", &sentUnix)
			if sentUnix > 0 {
				rtt := time.Since(time.Unix(0, sentUnix)).Milliseconds()
				stats.SetPing(rtt)
				pongMu.Lock()
				lastPongNano.Store(time.Now().UnixNano())
				timeoutFired.Store(false)
				pongMu.Unlock()
			}
		}
	})

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			now := time.Now()
			// Check deadman switch: if no PONG received within HeartbeatTimeout, flag packet loss/unresponsive
			pongMu.Lock()
			elapsed := time.Since(time.Unix(0, lastPongNano.Load()))
			pongMu.Unlock()
			if elapsed > HeartbeatTimeout {
				stats.SetPing(-1)
				if onTimeout != nil && !timeoutFired.Swap(true) {
					onTimeout()
				}
			}
			_ = dc.SendText(fmt.Sprintf("%s%d", pingPrefix, now.UnixNano()))
		}
	}
}

// MeasurePing is kept for backward-compatibility.
func MeasurePing(ctx context.Context, dc *webrtc.DataChannel, stats *metrics.StatsTracker) {
	StartHeartbeat(ctx, dc, stats)
}
