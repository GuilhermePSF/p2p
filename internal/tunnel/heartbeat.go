package tunnel

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/GuilhermePSF/p2p/internal/metrics"
	"github.com/pion/webrtc/v4"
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

	dc.OnMessage(func(msg webrtc.DataChannelMessage) {
		text := string(msg.Data)
		switch {
		case strings.HasPrefix(text, pingPrefix):
			if err := dc.SendText(pongPrefix + text[len(pingPrefix):]); err != nil {
				return
			}
		case strings.HasPrefix(text, pongPrefix):
			sentUnix, err := strconv.ParseInt(text[len(pongPrefix):], 10, 64)
			if err != nil || sentUnix <= 0 {
				return
			}
			stats.SetPing(time.Since(time.Unix(0, sentUnix)).Milliseconds())
			lastPongNano.Store(time.Now().UnixNano())
			timeoutFired.Store(false)
		}
	})

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if time.Since(time.Unix(0, lastPongNano.Load())) > HeartbeatTimeout {
				stats.SetPing(-1)
				if onTimeout != nil && !timeoutFired.Swap(true) {
					onTimeout()
				}
			}
			if err := dc.SendText(fmt.Sprintf("%s%d", pingPrefix, time.Now().UnixNano())); err != nil {
				return
			}
		}
	}
}
