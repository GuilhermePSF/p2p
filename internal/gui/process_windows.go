//go:build windows

package gui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// KillOtherInstances terminates all other running playp2p.exe processes except this one.
func KillOtherInstances() {
	myPid := os.Getpid()
	binName := filepath.Base(os.Args[0])
	if !strings.HasSuffix(strings.ToLower(binName), ".exe") {
		binName += ".exe"
	}
	filter := fmt.Sprintf("PID ne %d", myPid)
	_ = exec.Command("taskkill", "/F", "/FI", filter, "/IM", binName, "/T").Run()
	if !strings.EqualFold(binName, "playp2p.exe") {
		_ = exec.Command("taskkill", "/F", "/FI", filter, "/IM", "playp2p.exe", "/T").Run()
	}
}
