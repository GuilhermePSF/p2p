package p2p

import (
	"context"
	"fmt"
	"time"

	"github.com/pion/webrtc/v4"
	"playp2p/internal/logger"
)

// DefaultICEServers provides fast, free, public STUN servers for NAT hole punching.
var DefaultICEServers = []webrtc.ICEServer{
	{URLs: []string{"stun:stun.l.google.com:19302"}},
	{URLs: []string{"stun:stun1.l.google.com:19302"}},
	{URLs: []string{"stun:stun.cloudflare.com:3478"}},
	{URLs: []string{"stun:stun.freeswitch.org:3478"}},
}

// EngineConfig holds configuration for creating WebRTC peer connections.
type EngineConfig struct {
	ICEServers []webrtc.ICEServer
	Logger     *logger.Logger
}

// NewPeerConnection creates an optimized Pion WebRTC peer connection.
func NewPeerConnection(cfg EngineConfig) (*webrtc.PeerConnection, error) {
	servers := cfg.ICEServers
	if len(servers) == 0 {
		servers = DefaultICEServers
	}

	settingEngine := webrtc.SettingEngine{}
	// Set keepalive timeout for NAT mappings
	settingEngine.SetICETimeouts(5*time.Second, 15*time.Second, 2*time.Second)

	api := webrtc.NewAPI(webrtc.WithSettingEngine(settingEngine))

	config := webrtc.Configuration{
		ICEServers: servers,
	}

	return api.NewPeerConnection(config)
}

// MeasurePing periodically sends heartbeats over a control DataChannel to measure true P2P latency.
func MeasurePing(ctx context.Context, dc *webrtc.DataChannel, stats *StatsTracker) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	dc.OnMessage(func(msg webrtc.DataChannelMessage) {
		str := string(msg.Data)
		if len(str) > 5 && str[:5] == "PING:" {
			// Reply with PONG:
			_ = dc.SendText("PONG:" + str[5:])
		} else if len(str) > 5 && str[:5] == "PONG:" {
			var sentUnix int64
			_, _ = fmt.Sscanf(str[5:], "%d", &sentUnix)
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
			_ = dc.SendText(fmt.Sprintf("PING:%d", time.Now().UnixNano()))
		}
	}
}
