package cli

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	"github.com/spf13/cobra"

	"github.com/GuilhermePSF/p2p/internal/facade"
	"github.com/GuilhermePSF/p2p/internal/logger"
	"github.com/GuilhermePSF/p2p/internal/signaling"
)

func newHostCmd() *cobra.Command {
	var port int
	var room string
	var password string

	cmd := &cobra.Command{
		Use:   "host",
		Short: "Expose a local TCP service through a P2P tunnel",
		Example: `  p2p host --port 6969
  p2p host -p 8080 -r CRAFT-89
  p2p host -p 6969 --password mypassword`,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			if port <= 0 {
				port = 8080
			}
			room = strings.ToUpper(strings.TrimSpace(room))
			if room == "" {
				room = signaling.GenerateRandomRoomCode()
			}

			engine := facade.NewEngine(logger.DefaultLogger)
			st, err := engine.Host(ctx, facade.HostConfig{TargetPort: port, RoomCode: room, Password: password})
			if err != nil {
				return fmt.Errorf("host failed: %w", err)
			}

			clipNote := ""
			if err := clipboard.WriteAll(st.Room); err != nil {
				logger.DefaultLogger.Debug("Clipboard copy failed: %v", err)
			} else {
				clipNote = "  (copied to clipboard)"
			}

			fmt.Printf("Tunneling local port %d\n", st.TargetPort)
			fmt.Printf("  Room Code    : %s%s\n", st.Room, clipNote)
			fmt.Printf("  Join Command : p2p join %s\n", st.Room)
			fmt.Println()

			// Advisory check if the target service is listening on that port yet
			dialer := &net.Dialer{Timeout: 50 * time.Millisecond}
			testConn, testErr := dialer.DialContext(ctx, "tcp", fmt.Sprintf("127.0.0.1:%d", st.TargetPort))
			if testErr == nil {
				if cerr := testConn.Close(); cerr != nil {
					logger.DefaultLogger.Debug("Closing port probe socket: %v", cerr)
				}
			} else {
				fmt.Printf("[notice] Local target port %d has no active listener yet.\n", st.TargetPort)
				fmt.Printf("         Make sure the service you want to expose is running on port %d.\n\n", st.TargetPort)
			}

			fmt.Printf("Waiting for a peer to join on %s... (Ctrl+C to disconnect)\n", st.Room)
			monitorSession(ctx, engine)
			return nil
		},
	}

	cmd.Flags().IntVarP(&port, "port", "p", 8080, "Local TCP port to expose")
	cmd.Flags().StringVarP(&room, "room", "r", "", "Custom room code (auto-generated if empty)")
	cmd.Flags().StringVarP(&password, "password", "x", "", "Optional password gating who can decrypt your room offer")

	return cmd
}
