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
		a.focusIdx = 0
		a.portInput.Focus()
		return a, nil
	case "2":
		a.currentView = ViewJoin
		a.isHost = false
		a.focusIdx = 0
		a.portInput.Focus()
		return a, nil
	}
	return a, nil
}

func (a *App) renderMenuView() string {
	var b strings.Builder

	b.WriteString(TitleStyle.Render("⚡ PLAYP2P ⚡\nHigh-Performance P2P Game Tunnel Bridge"))
	b.WriteString("\n")
	b.WriteString(SubtitleStyle.Render("Zero servers. Zero relays. Direct WebRTC UDP Hole Punching."))
	b.WriteString("\n\n")

	b.WriteString("[1] Host Game Room (Server)\n")
	b.WriteString(CardMutedStyle.Render("    Expose local game port (25565) directly over P2P.\n\n"))

	b.WriteString("[2] Join Game Room (Player)\n")
	b.WriteString(CardMutedStyle.Render("    Paste host invite token and bind local loopback port.\n\n"))

	footer := fmt.Sprintf("%s Select Host  •  %s Select Join  •  %s Quit",
		KeyStyle.Render("[1]"),
		KeyStyle.Render("[2]"),
		KeyStyle.Render("[q]"),
	)
	b.WriteString(FooterStyle.Render(footer))

	return b.String()
}
