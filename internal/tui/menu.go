package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func (a *App) handleMenuKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "1", "h":
		a.currentView = ViewHost
		a.isHost = true
		a.hostStep = HostStepInputPort
		a.focusIdx = 0
		a.portInput.Focus()
		return a, nil
	case "2", "j":
		a.currentView = ViewJoin
		a.isHost = false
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

	b.WriteString("[1] Host Game Room\n")
	b.WriteString(CardMutedStyle.Render("    Expose local game port (e.g. 25565) directly over P2P.\n\n"))

	b.WriteString("[2] Join Game Room\n")
	b.WriteString(CardMutedStyle.Render("    Paste host offer token and bind local loopback port.\n\n"))

	footer := fmt.Sprintf("%s Host  •  %s Join  •  %s Quit",
		KeyStyle.Render("[1]"),
		KeyStyle.Render("[2]"),
		KeyStyle.Render("[q]"),
	)
	b.WriteString(FooterStyle.Render(footer))

	return b.String()
}
