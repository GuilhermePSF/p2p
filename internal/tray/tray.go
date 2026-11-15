package tray

import (
	_ "embed"
	"runtime"
	"sync"

	"fyne.io/systray"
	"playp2p/internal/gui"
)

//go:embed assets/icon.png
var iconPNG []byte

//go:embed assets/icon.ico
var iconICO []byte

var (
	statusItem *systray.MenuItem
	statusMu   sync.Mutex
)

// Run initializes the system tray icon, menu entries, and event loop.
// It blocks until Quit() is invoked.
func Run(guiURL string, onShutdown func(), onKillAll func()) {
	var shutdownOnce sync.Once
	safeShutdown := func() {
		shutdownOnce.Do(func() {
			if onShutdown != nil {
				onShutdown()
			}
		})
	}

	onReady := func() {
		if runtime.GOOS == "windows" {
			systray.SetIcon(iconICO)
		} else {
			systray.SetIcon(iconPNG)
		}

		systray.SetTitle("PlayP2P")
		systray.SetTooltip("PlayP2P - Terminal Bridge")
		systray.SetOnTapped(func() {
			_ = gui.OpenBrowser(guiURL)
		})

		mOpen := systray.AddMenuItem("Open Web GUI", "Open the PlayP2P dashboard in your browser")

		statusMu.Lock()
		statusItem = systray.AddMenuItem("Status: Active", "Server is running")
		statusItem.Disable()
		statusMu.Unlock()

		systray.AddSeparator()
		mKillAll := systray.AddMenuItem("Kill All Instances", "Terminate all background playp2p processes")
		mQuit := systray.AddMenuItem("Quit PlayP2P", "Shut down PlayP2P")

		go func() {
			for {
				select {
				case <-mOpen.ClickedCh:
					_ = gui.OpenBrowser(guiURL)
				case <-mKillAll.ClickedCh:
					if onKillAll != nil {
						onKillAll()
					}
					safeShutdown()
					systray.Quit()
					return
				case <-mQuit.ClickedCh:
					safeShutdown()
					systray.Quit()
					return
				}
			}
		}()
	}

	onExit := func() {
		safeShutdown()
	}

	systray.Run(onReady, onExit)
}

// SetStatus updates the status item in the system tray menu.
func SetStatus(status string) {
	statusMu.Lock()
	defer statusMu.Unlock()
	if statusItem != nil {
		statusItem.SetTitle("Status: " + status)
	}
}

// Quit requests the system tray loop to terminate.
func Quit() {
	systray.Quit()
}
