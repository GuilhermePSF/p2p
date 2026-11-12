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

func generateJoinAnswerCmd(cp *p2p.ClientPeer) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		token, err := cp.Init(ctx)
		return JoinAnswerReadyMsg{Token: token, Err: err}
	}
}

func (a *App) handleJoinKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg.String() {
	case "tab", "down":
		a.focusIdx = (a.focusIdx + 1) % 2
		a.updateFocus()
		return a, nil
	case "shift+tab", "up":
		a.focusIdx = (a.focusIdx - 1 + 2) % 2
		a.updateFocus()
		return a, nil
	case "enter":
		if a.joinStep == JoinStepInputToken {
			offer := strings.TrimSpace(a.tokenInput.Value())
			if offer == "" {
				if a.focusIdx == 0 {
					a.focusIdx = 1
					a.updateFocus()
					return a, nil
				}
				a.showToast("Paste host's invite token first", true)
				return a, nil
			}

			port, _ := strconv.Atoi(a.portInput.Value())
			if port <= 0 {
				port = 25565
			}

			cp := p2p.NewClientPeer(p2p.ClientConfig{
				LocalPort:  port,
				OfferToken: offer,
				Logger:     a.log,
			})
			a.clientPeer = cp
			a.stats = cp.Stats()
			a.joinStep = JoinStepGathering
			a.portInput.Blur()
			a.tokenInput.Blur()
			return a, generateJoinAnswerCmd(cp)
		}
	}

	if a.joinStep == JoinStepInputToken {
		if a.focusIdx == 0 {
			var cmd tea.Cmd
			a.portInput, cmd = a.portInput.Update(msg)
			cmds = append(cmds, cmd)
		} else {
			var cmd tea.Cmd
			a.tokenInput, cmd = a.tokenInput.Update(msg)
			cmds = append(cmds, cmd)
		}
	}

	return a, tea.Batch(cmds...)
}

func (a *App) renderJoinView() string {
	var b strings.Builder

	b.WriteString(TitleStyle.Render("PLAYP2P // JOIN ROOM"))
	b.WriteString("\n")
	b.WriteString(SubtitleStyle.Render("bind local loopback port and connect to host over WebRTC"))
	b.WriteString("\n\n")

	b.WriteString("Local Loopback Port:\n")
	b.WriteString(a.portInput.View())
	b.WriteString("\n\n")

	b.WriteString("Host's Invite Token (P2P-OFFER-...):\n")
	b.WriteString(a.tokenInput.View())
	b.WriteString("\n\n")

	switch a.joinStep {
	case JoinStepInputToken:
		b.WriteString(ButtonActive.Render("[Enter] Connect to Room"))
		b.WriteString("\n\n")

	case JoinStepGathering:
		b.WriteString(CardMutedStyle.Render("[ gathering STUN & local ICE candidates... ]"))
		b.WriteString("\n\n")
	}

	if a.toast != "" {
		if a.toastIsErr {
			b.WriteString(ToastErrorStyle.Render(" " + a.toast + " "))
		} else {
			b.WriteString(ToastStyle.Render(" " + a.toast + " "))
		}
		b.WriteString("\n\n")
	}

	footer := fmt.Sprintf("%s Back to Menu  •  %s Switch Input",
		KeyStyle.Render("[esc]"),
		KeyStyle.Render("Tab"),
	)
	b.WriteString(FooterStyle.Render(footer))

	return b.String()
}
