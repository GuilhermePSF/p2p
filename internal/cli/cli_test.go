package cli_test

import (
	"testing"

	"github.com/GuilhermePSF/p2p/internal/cli"
)

func TestCLI_Help(t *testing.T) {
	if err := cli.ExecuteArgs([]string{"--help"}); err != nil {
		t.Fatalf("expected nil error on --help, got: %v", err)
	}

	if err := cli.ExecuteArgs([]string{"host", "--help"}); err != nil {
		t.Fatalf("expected nil error on host --help, got: %v", err)
	}

	if err := cli.ExecuteArgs([]string{"join", "--help"}); err != nil {
		t.Fatalf("expected nil error on join --help, got: %v", err)
	}

	if err := cli.ExecuteArgs([]string{"ping", "--help"}); err != nil {
		t.Fatalf("expected nil error on ping --help, got: %v", err)
	}
}
