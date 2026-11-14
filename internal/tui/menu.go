package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func (a *App) handleMenuKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "1":
		a.currentView = ViewHost
		a.isHost = true
		a.useDHT = true
		a.hostStep = HostStepInputPort
		a.focusIdx = 0
		a.portInput.Focus()
		return a, nil
	case "2":
		a.currentView = ViewJoin
		a.isHost = false
		a.useDHT = true
		a.joinStep = JoinStepInputToken
		a.focusIdx = 1
		a.roomInput.Focus()
		return a, nil
	case "3":
		a.currentView = ViewHost
		a.isHost = true
		a.useDHT = false
		a.hostStep = HostStepInputPort
		a.focusIdx = 0
		a.portInput.Focus()
		return a, nil
	case "4":
		a.currentView = ViewJoin
		a.isHost = false
		a.useDHT = false
		a.joinStep = JoinStepInputToken
		a.focusIdx = 1
		a.tokenInput.Focus()
		return a, nil
	case "q":
		return a, tea.Quit
	}
	return a, nil
}

func (a *App) renderMenuView() string {
	var b strings.Builder

	b.WriteString(TitleStyle.Render("PLAYP2P // TERMINAL GAME TUNNEL"))
	b.WriteString("\n")
	b.WriteString(SubtitleStyle.Render("direct webrtc p2p • zero relays • udp hole punching"))
	b.WriteString("\n\n")

	b.WriteString("[1] Host via Room Code (BitTorrent DHT)\n")
	b.WriteString(CardMutedStyle.Render("    Automated peer discovery over decentralized DHT. Zero copy/paste.\n\n"))

	b.WriteString("[2] Join via Room Code (BitTorrent DHT)\n")
	b.WriteString(CardMutedStyle.Render("    Enter room code (e.g. CRAFT-8910) and connect directly to host.\n\n"))

	b.WriteString("[3] Host via Manual Token (Air-gapped)\n")
	b.WriteString(CardMutedStyle.Render("    Generate Base64 offer token for manual copy/paste.\n\n"))

	b.WriteString("[4] Join via Manual Token (Air-gapped)\n")
	b.WriteString(CardMutedStyle.Render("    Paste Base64 offer token from host.\n\n"))

	footer := fmt.Sprintf("%s DHT Host  •  %s DHT Join  •  %s Manual Host  •  %s Manual Join  •  %s Quit",
		KeyStyle.Render("[1]"),
		KeyStyle.Render("[2]"),
		KeyStyle.Render("[3]"),
		KeyStyle.Render("[4]"),
		KeyStyle.Render("[q]"),
	)
	b.WriteString(FooterStyle.Render(footer))

	return b.String()
}
