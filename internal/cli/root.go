package cli

import (
	"github.com/spf13/cobra"
)

// headless is set via --headless; it exists for discoverability/help text only —
// typing any subcommand already runs headless, this flag just documents intent
// and lets `p2p --headless` print usage instead of launching the GUI.
var headless bool

// NewRootCmd constructs the root cobra command for p2p.
func NewRootCmd() *cobra.Command {
	rootCmd := &cobra.Command{
		Use:   "p2p",
		Short: "Play2P - Decentralized Zero-Config P2P TCP Tunnel",
		Long: `Play2P establishes a direct peer-to-peer tunnel between two machines on
different networks for any TCP service, using WebRTC and BitTorrent DHT.

Run 'p2p' with no arguments to launch the GUI, or use a subcommand below for
headless operation.`,
	}

	rootCmd.PersistentFlags().BoolVar(&headless, "headless", false, "headless mode (implied by any subcommand)")

	rootCmd.AddCommand(newHostCmd())
	rootCmd.AddCommand(newJoinCmd())
	rootCmd.AddCommand(newPingCmd())

	return rootCmd
}

// Execute runs the root p2p CLI command with os.Args.
func Execute() error {
	return NewRootCmd().Execute()
}

// ExecuteArgs runs the p2p CLI with explicit arguments (useful for testing).
func ExecuteArgs(args []string) error {
	cmd := NewRootCmd()
	cmd.SetArgs(args)
	return cmd.Execute()
}
