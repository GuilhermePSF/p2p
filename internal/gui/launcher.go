package gui

import (
	"fmt"
	"os/exec"
	"runtime"
)

// OpenBrowser opens the URL in the system's default web browser.
func OpenBrowser(url string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("cmd", "/c", "start", "", url).Start()
	case "darwin":
		return exec.Command("open", url).Start()
	default:
		// Linux, BSD, etc.
		if _, err := exec.LookPath("xdg-open"); err == nil {
			return exec.Command("xdg-open", url).Start()
		}
		return fmt.Errorf("xdg-open not found")
	}
}
