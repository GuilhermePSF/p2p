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

func newJoinCmd() *cobra.Command {
	var port int
	var room string
	var password string
	var peerIP string

	cmd := &cobra.Command{
		Use:   "join [ROOM_CODE]",
		Short: "Connect to a remote host's tunneled TCP service",
		Example: `  p2p join CRAFT-89
  p2p join CRAFT-89 --port 6969
  p2p join CRAFT-89 --peer 203.0.113.5
  p2p join -r CRAFT-89 -p 8080 --password mypassword`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 && room == "" {
				room = args[0]
			}
			room = strings.ToUpper(strings.TrimSpace(room))
			if room == "" {
				return fmt.Errorf("room code is required (e.g. 'p2p join CRAFT-89')")
			}

			if port <= 0 {
				port = 8080
			}
			peerIP = strings.TrimSpace(peerIP)

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			engine := facade.NewEngine(logger.DefaultLogger)

			if peerIP != "" {
				fmt.Printf("Connecting directly to host [%s] at %s...\n", room, peerIP)
			} else {
				fmt.Printf("Searching for room [%s] on the signaling mesh...\n", room)
			}

			joinCtx, joinCancel := context.WithTimeout(ctx, 65*time.Second)
			defer joinCancel()

			st, err := engine.Join(joinCtx, facade.JoinConfig{
				LocalPort: port,
				RoomCode:  room,
				Password:  password,
				PeerIP:    peerIP,
			})
			if err != nil {
				return fmt.Errorf("join failed: %w", err)
			}

			fmt.Printf("Connected to room [%s]\n", st.Room)
			fmt.Printf("  Local port : 127.0.0.1:%d\n\n", st.TargetPort)

			fmt.Printf("Tunnel active on port %d. (Ctrl+C to disconnect)\n", st.TargetPort)
			monitorSession(ctx, engine)
			return nil
		},
	}

	cmd.Flags().StringVarP(&room, "room", "r", "", "Host room code to join")
	cmd.Flags().IntVarP(&port, "port", "p", 8080, "Local port to bind for the tunneled connection")
	cmd.Flags().StringVarP(&password, "password", "x", "", "Password the host set (must match)")
	cmd.Flags().StringVar(&peerIP, "peer", "", "Optional known host IP for a faster direct connection")

	return cmd
}
