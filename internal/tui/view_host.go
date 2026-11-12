package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	tea "github.com/charmbracelet/bubbletea"
	"playp2p/internal/p2p"
)

func generateHostOfferCmd(hp *p2p.HostPeer) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		token, err := hp.Init(ctx)
		return HostOfferReadyMsg{Token: token, Err: err}
	}
}

func connectHostAnswerCmd(hp *p2p.HostPeer, answer string) tea.Cmd {
	return func() tea.Msg {
		err := hp.ConnectRemoteAnswer(answer)
		return HostAnswerConnectedMsg{Err: err}
	}
}

func (a *App) handleHostKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg.String() {
	case "tab", "down":
		if a.hostStep == HostStepOfferReady {
			a.focusIdx = (a.focusIdx + 1) % 3
			a.updateFocus()
			return a, nil
		}
	case "shift+tab", "up":
		if a.hostStep == HostStepOfferReady {
			a.focusIdx = (a.focusIdx - 1 + 3) % 3
			a.updateFocus()
			return a, nil
		}
	case " ":
		// Space on focused copy button
		if a.hostStep == HostStepOfferReady && a.focusIdx == 0 {
			if a.generatedToken != "" {
				_ = clipboard.WriteAll(a.generatedToken)
				a.showToast("Offer copied to clipboard!", false)
			}
			a.focusIdx = 1
			a.updateFocus()
			return a, nil
		}
	case "enter":
		if a.hostStep == HostStepInputPort {
			port, _ := strconv.Atoi(a.portInput.Value())
			if port <= 0 {
				port = 25565
			}
			hp := p2p.NewHostPeer(p2p.HostConfig{GamePort: port, Logger: a.log})
			a.hostPeer = hp
			a.stats = hp.Stats()
			a.hostStep = HostStepGathering
			a.portInput.Blur()
			return a, generateHostOfferCmd(hp)
		} else if a.hostStep == HostStepOfferReady {
			if a.focusIdx == 0 {
				// Copy button activated
				if a.generatedToken != "" {
					_ = clipboard.WriteAll(a.generatedToken)
					a.showToast("Offer copied to clipboard!", false)
				}
				a.focusIdx = 1
				a.updateFocus()
				return a, nil
			}
			ans := strings.TrimSpace(a.answerInput.Value())
			if ans == "" {
				a.showToast("Paste player's answer token first", true)
				return a, nil
			}
			a.hostStep = HostStepConnecting
			a.answerInput.Blur()
			return a, connectHostAnswerCmd(a.hostPeer, ans)
		}
	}

	if a.hostStep == HostStepInputPort {
		var cmd tea.Cmd
		a.portInput, cmd = a.portInput.Update(msg)
		cmds = append(cmds, cmd)
	} else if a.hostStep == HostStepOfferReady {
		if a.focusIdx == 1 {
			var cmd tea.Cmd
			a.answerInput, cmd = a.answerInput.Update(msg)
			cmds = append(cmds, cmd)
		}
	}

	return a, tea.Batch(cmds...)
}

func (a *App) renderHostView() string {
	var b strings.Builder

	b.WriteString(TitleStyle.Render("PLAYP2P // HOST ROOM"))
	b.WriteString("\n")
	b.WriteString(SubtitleStyle.Render("expose local game port directly over P2P WebRTC"))
	b.WriteString("\n\n")

	b.WriteString("Local Game Port:\n")
	b.WriteString(a.portInput.View())
	b.WriteString("\n\n")

	switch a.hostStep {
	case HostStepInputPort:
		b.WriteString(ButtonActive.Render("[Enter] Generate Invite Token"))
		b.WriteString("\n\n")

	case HostStepGathering:
		b.WriteString(CardMutedStyle.Render("[ gathering STUN & local ICE candidates... ]"))
		b.WriteString("\n\n")

	case HostStepOfferReady:
		b.WriteString(BadgeConnected.Render(" OFFER READY "))
		b.WriteString("\n\n")

		tokenPreview := a.generatedToken
		if len(tokenPreview) > 52 {
			tokenPreview = tokenPreview[:52] + "..."
		}
		b.WriteString("Invite Token (share with player):\n")
		b.WriteString(CardMutedStyle.Render(tokenPreview))
		b.WriteString("\n\n")

		if a.focusIdx == 0 {
			b.WriteString(ButtonActive.Render("[ Copy Offer Token ]"))
			b.WriteString(KeyStyle.Render(" <- focused (press Enter, Space, or [c])"))
		} else {
			b.WriteString(ButtonInactive.Render("[ Copy Offer Token ]"))
		}
		b.WriteString("\n\n")

		b.WriteString("Paste Player's Answer Token:\n")
		b.WriteString(a.answerInput.View())
		b.WriteString("\n\n")

		if a.focusIdx == 2 {
			b.WriteString(ButtonActive.Render("[ Connect P2P Tunnel ]"))
		} else {
			b.WriteString(ButtonInactive.Render("[ Connect P2P Tunnel ]"))
		}
		b.WriteString("\n\n")

	case HostStepConnecting:
		b.WriteString(CardMutedStyle.Render("[ applying answer & establishing P2P tunnel... ]"))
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

	footer := fmt.Sprintf("%s Back/Blur  •  %s Switch Focus  •  %s Yank Token",
		KeyStyle.Render("[esc]"),
		KeyStyle.Render("Tab"),
		KeyStyle.Render("[ctrl+y]"),
	)
	b.WriteString(FooterStyle.Render(footer))

	return b.String()
}
