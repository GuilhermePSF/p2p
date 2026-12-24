package cli_test

import (
	"testing"

	"github.com/GuilhermePSF/p2p/internal/cli"
)

func executeArgs(args []string) error {
	cmd := cli.NewRootCmd()
	cmd.SetArgs(args)
	return cmd.Execute()
}

func TestCLI_Help(t *testing.T) {
	if err := executeArgs([]string{"--help"}); err != nil {
		t.Fatalf("expected nil error on --help, got: %v", err)
	}

	if err := executeArgs([]string{"host", "--help"}); err != nil {
		t.Fatalf("expected nil error on host --help, got: %v", err)
	}

	if err := executeArgs([]string{"join", "--help"}); err != nil {
		t.Fatalf("expected nil error on join --help, got: %v", err)
	}

	if err := executeArgs([]string{"ping", "--help"}); err != nil {
		t.Fatalf("expected nil error on ping --help, got: %v", err)
	}

	pingCmd, _, err := cli.NewRootCmd().Find([]string{"ping"})
	if err != nil {
		t.Fatalf("expected ping subcommand, got: %v", err)
	}
	if f := pingCmd.Flags().Lookup("password"); f == nil || f.Shorthand != "x" {
		t.Fatalf("expected ping --password/-x flag, got: %+v", f)
	}
}
