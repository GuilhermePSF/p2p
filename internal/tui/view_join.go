package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"playp2p/internal/p2p"
)

func (a *App) handleJoinKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg.String() {
	case "tab", "down":
		a.focusIdx = (a.focusIdx + 1) % 2
		a.updateFocus()
	case "shift+tab", "up":
		a.focusIdx = (a.focusIdx - 1 + 2) % 2
		a.updateFocus()
	case "enter":
		port, _ := strconv.Atoi(a.portInput.Value())
		if port <= 0 {
			port = 25565
		}
		offer := strings.TrimSpace(a.tokenInput.Value())
		if offer != "" {
			cp := p2p.NewClientPeer(p2p.ClientConfig{
				LocalPort:  port,
				OfferToken: offer,
				Logger:     a.log,
			})
			a.clientPeer = cp
			a.stats = cp.Stats()

			token, err := cp.Init(context.Background())
			if err == nil {
				a.generatedToken = token
				a.currentView = ViewDashboard
			}
		}
	}

	if a.focusIdx == 0 {
		var cmd tea.Cmd
		a.portInput, cmd = a.portInput.Update(msg)
		cmds = append(cmds, cmd)
	} else if a.focusIdx == 1 {
		var cmd tea.Cmd
		a.tokenInput, cmd = a.tokenInput.Update(msg)
		cmds = append(cmds, cmd)
	}

	return a, tea.Batch(cmds...)
}

func (a *App) renderJoinView() string {
	var b strings.Builder

	b.WriteString(TitleStyle.Render("🕹️ Join Game Mode"))
	b.WriteString("\n\n")
	b.WriteString("Local Loopback Port: ")
	b.WriteString(a.portInput.View())
	b.WriteString("\n\n")

	b.WriteString("Paste Host's Invite Code:\n")
	b.WriteString(a.tokenInput.View())
	b.WriteString("\n\n")

	b.WriteString(ButtonActive.Render("Press [Enter] to Connect"))
	b.WriteString("\n\n")

	b.WriteString(FooterStyle.Render(fmt.Sprintf("%s Back to Menu  •  %s Navigate", KeyStyle.Render("[b]"), KeyStyle.Render("Tab"))))
	return b.String()
}
