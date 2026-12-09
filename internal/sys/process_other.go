//go:build !windows

package sys

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// KillOtherInstances terminates all other running p2p processes except this one.
func KillOtherInstances() {
	myPid := os.Getpid()
	binName := filepath.Base(os.Args[0])
	names := []string{binName}
	if binName != "p2p" {
		names = append(names, "p2p")
	}

	for _, name := range names {
		out, err := exec.Command("pgrep", name).Output()
		if err != nil {
			continue
		}
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		for _, line := range lines {
			pid, err := strconv.Atoi(strings.TrimSpace(line))
			if err == nil && pid != myPid && pid > 1 {
				_ = syscall.Kill(pid, syscall.SIGTERM)
			}
		}
	}
}
