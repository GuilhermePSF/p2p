package gui

import (
	"fmt"
	"os/exec"
	"runtime"
)

// OpenAppWindow opens the GUI in a dedicated desktop app window (or system browser).
func OpenAppWindow(url string) error {
	switch runtime.GOOS {
	case "windows":
		// Try Microsoft Edge or Chrome in app-window mode
		candidates := []string{"msedge", "chrome", "brave"}
		for _, name := range candidates {
			if path, err := exec.LookPath(name); err == nil {
				return exec.Command(path, fmt.Sprintf("--app=%s", url)).Start()
			}
		}
		return exec.Command("cmd", "/c", "start", url).Start()

	case "darwin":
		// macOS
		candidates := []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
		}
		for _, path := range candidates {
			if err := exec.Command(path, fmt.Sprintf("--app=%s", url)).Start(); err == nil {
				return nil
			}
		}
		return exec.Command("open", url).Start()

	default:
		// Linux / BSD
		candidates := []string{"brave", "google-chrome", "chromium", "chromium-browser", "microsoft-edge"}
		for _, name := range candidates {
			if path, err := exec.LookPath(name); err == nil {
				return exec.Command(path, fmt.Sprintf("--app=%s", url)).Start()
			}
		}
		return exec.Command("xdg-open", url).Start()
	}
}
