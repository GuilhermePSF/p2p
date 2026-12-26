package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/GuilhermePSF/p2p/internal/logger"
)

// headless is set via --headless; it exists for discoverability/help text only —
// typing any subcommand already runs headless, this flag just documents intent
// and lets `p2p --headless` print usage instead of launching the GUI.
var headless bool
var verbose bool

// NewRootCmd constructs the root cobra command for p2p.
func NewRootCmd() *cobra.Command {
	rootCmd := &cobra.Command{
		Use:   "p2p",
		Short: "p2p - Decentralized Zero-Config P2P TCP Tunnel",
		Long: `p2p establishes a direct peer-to-peer tunnel between two machines on
different networks for any TCP service, using WebRTC and BitTorrent DHT.

Run 'p2p' with no arguments to launch the GUI, or use a subcommand below for
headless operation.`,
		PersistentPreRun: func(_ *cobra.Command, _ []string) {
			if verbose {
				logger.DefaultLogger.Subscribe(func(e logger.LogEntry) {
					fmt.Fprintln(os.Stderr, e.String())
				})
			}
		},
	}

	rootCmd.PersistentFlags().BoolVar(&headless, "headless", false, "headless mode (implied by any subcommand)")
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "print live signaling, UPnP, and WebRTC ICE logs to stderr")

	rootCmd.AddCommand(newHostCmd())
	rootCmd.AddCommand(newJoinCmd())
	rootCmd.AddCommand(newPingCmd())

	return rootCmd
}

// Execute runs the root p2p CLI command with os.Args.
func Execute() error {
	return NewRootCmd().Execute()
}
