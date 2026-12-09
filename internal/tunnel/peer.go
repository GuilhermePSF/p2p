package tunnel

import (
	"context"
	"github.com/GuilhermePSF/p2p/internal/logger"
	"github.com/GuilhermePSF/p2p/internal/metrics"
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
