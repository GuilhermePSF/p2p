package p2p

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/pion/webrtc/v4"
)

const (
	HeartbeatInterval = 2 * time.Second
	pingPrefix        = "PING:"
	pongPrefix        = "PONG:"
)

// StartHeartbeat initiates periodic RTT ping measurements over a dedicated control DataChannel.
func StartHeartbeat(ctx context.Context, dc *webrtc.DataChannel, stats *StatsTracker) {
	ticker := time.NewTicker(HeartbeatInterval)
	defer ticker.Stop()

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
			}
		}
	})

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = dc.SendText(fmt.Sprintf("%s%d", pingPrefix, time.Now().UnixNano()))
		}
	}
}

// MeasurePing is kept for backward-compatibility.
func MeasurePing(ctx context.Context, dc *webrtc.DataChannel, stats *StatsTracker) {
	StartHeartbeat(ctx, dc, stats)
}
