package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"playp2p/internal/p2p"
)

func (a *App) handleHostKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg.String() {
	case "tab", "down":
		a.focusIdx = (a.focusIdx + 1) % 3
		a.updateFocus()
	case "shift+tab", "up":
		a.focusIdx = (a.focusIdx - 1 + 3) % 3
		a.updateFocus()
	case "enter":
		if a.focusIdx == 0 || a.focusIdx == 1 {
			// Generate Offer token
			port, _ := strconv.Atoi(a.portInput.Value())
			if port <= 0 {
				port = 25565
			}
			hp := p2p.NewHostPeer(p2p.HostConfig{GamePort: port, Logger: a.log})
			a.hostPeer = hp
			a.stats = hp.Stats()

			token, err := hp.Init(context.Background())
			if err == nil {
				a.generatedToken = token
				a.focusIdx = 2
				a.answerInput.Focus()
				a.toast = "Offer generated! Press [c] to copy."
				a.toastExpires = time.Now().Add(3 * time.Second)
			}
		} else if a.focusIdx == 2 {
			// Connect Answer token
			ans := strings.TrimSpace(a.answerInput.Value())
			if ans != "" && a.hostPeer != nil {
				_ = a.hostPeer.ConnectRemoteAnswer(ans)
				a.currentView = ViewDashboard
			}
		}
	}

	if a.focusIdx == 0 {
		var cmd tea.Cmd
		a.portInput, cmd = a.portInput.Update(msg)
		cmds = append(cmds, cmd)
	} else if a.focusIdx == 2 {
		var cmd tea.Cmd
		a.answerInput, cmd = a.answerInput.Update(msg)
		cmds = append(cmds, cmd)
	}

	return a, tea.Batch(cmds...)
}

func (a *App) renderHostView() string {
	var b strings.Builder

	b.WriteString(TitleStyle.Render("🎮 Host Game Mode"))
	b.WriteString("\n\n")
	b.WriteString("Local Game Port: ")
	b.WriteString(a.portInput.View())
	b.WriteString("\n\n")

	if a.generatedToken != "" {
		b.WriteString(BadgeConnected.Render("Offer Generated!"))
		b.WriteString(fmt.Sprintf(" (Press %s to copy)\n", KeyStyle.Render("[c]")))
		b.WriteString(CardMutedStyle.Render(fmt.Sprintf("Token: %s...\n\n", a.generatedToken[:min(40, len(a.generatedToken))])))

		b.WriteString("Paste Player's Answer Code:\n")
		b.WriteString(a.answerInput.View())
		b.WriteString("\n\n")
	} else {
		b.WriteString(ButtonActive.Render("Press [Enter] to Generate Offer"))
		b.WriteString("\n\n")
	}

	b.WriteString(FooterStyle.Render(fmt.Sprintf("%s Back to Menu  •  %s Navigate", KeyStyle.Render("[b]"), KeyStyle.Render("Tab"))))
	return b.String()
}
