package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/GuilhermePSF/p2p/internal/facade"
	"github.com/GuilhermePSF/p2p/internal/logger"
)

// monitorSession prints live telemetry from the engine's event stream and
// disconnects cleanly on Ctrl+C.
func monitorSession(ctx context.Context, engine facade.Engine) {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	eventCh, unsub := engine.Subscribe()
	defer unsub()

	for {
		select {
		case <-ctx.Done():
			return
		case <-sigCh:
			if err := engine.Disconnect(context.WithoutCancel(ctx)); err != nil {
				logger.DefaultLogger.Warn("Disconnect error: %v", err)
			}
			fmt.Println("\nDisconnected. Session idle.")
			return
		case ev, ok := <-eventCh:
			if !ok {
				return
			}
			switch ev.Type {
			case "connected":
				fmt.Printf("\nPeer connected via direct P2P (WebRTC) — tunneling port %d\n", ev.State.TargetPort)
			case "disconnected":
				fmt.Println("\nPeer disconnected.")
			case "target_refused":
				fmt.Printf("\n[warn] Incoming stream rejected: %s\n", ev.Message)
				fmt.Printf("       Make sure the target service is listening on port %d.\n\n", ev.State.TargetPort)
			case "stats":
				if ev.State.Connected {
					if ev.State.RTTMs >= 0 {
						fmt.Printf("\rTunnel active on port %d | RTT: %d ms | Down: %.1f KB/s | Up: %.1f KB/s",
							ev.State.TargetPort, ev.State.RTTMs, ev.State.RXRateKBps, ev.State.TXRateKBps)
					} else {
						fmt.Printf("\rTunnel active on port %d | RTT: TIMEOUT | Down: %.1f KB/s | Up: %.1f KB/s",
							ev.State.TargetPort, ev.State.RXRateKBps, ev.State.TXRateKBps)
					}
				}
			}
		}
	}
}
