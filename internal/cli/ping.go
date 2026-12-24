package cli

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/GuilhermePSF/p2p/internal/facade"
	"github.com/GuilhermePSF/p2p/internal/logger"
)

func newPingCmd() *cobra.Command {
	var password string

	cmd := &cobra.Command{
		Use:     "ping ROOM_CODE",
		Short:   "Check whether a room code is currently advertised on the signaling mesh",
		Example: "  p2p ping CRAFT-89\n  p2p ping CRAFT-89 --password mypassword",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			roomCode := strings.ToUpper(strings.TrimSpace(args[0]))

			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()

			engine := facade.NewEngine(logger.DefaultLogger)
			defer func() {
				if err := engine.Shutdown(); err != nil {
					logger.DefaultLogger.Debug("Shutdown error: %v", err)
				}
			}()

			fmt.Printf("Probing room [%s] on the signaling mesh...\n", roomCode)
			active, latencyMs, err := engine.Probe(ctx, roomCode, password)
			if err != nil {
				fmt.Printf("Room [%s] not found on the network (latency: %d ms)\n", roomCode, latencyMs)
				fmt.Printf("  Detail: %v\n", err)
				fmt.Println("  Ensure the host is online and running 'p2p host'.")
				return err
			}

			if active {
				fmt.Printf("Room [%s] is ACTIVE and discoverable\n", roomCode)
				fmt.Printf("  Discovery latency : %d ms\n", latencyMs)
				joinCmd := fmt.Sprintf("p2p join %s", roomCode)
				if password != "" {
					joinCmd += " -x <password>"
				}
				fmt.Printf("  Join Command      : %s\n", joinCmd)
			} else {
				fmt.Printf("Room [%s] not found on the network (latency: %d ms)\n", roomCode, latencyMs)
			}
			return nil
		},
	}

	cmd.Flags().StringVarP(&password, "password", "x", "", "Password the host set (must match)")

	return cmd
}
