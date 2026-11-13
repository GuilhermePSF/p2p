package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"playp2p/internal/dht"
	"playp2p/internal/logger"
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

func startDHTJoinCmd(getSignaler func() (*dht.RoomSignaler, error), l *logger.Logger, room string, port int) tea.Cmd {
	return func() tea.Msg {
		signaler, err := getSignaler()
		if err != nil {
			return DHTJoinDoneMsg{Err: fmt.Errorf("dht init: %w", err)}
		}

		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		offerToken, err := signaler.GetOffer(ctx, room)
		if err != nil {
			return DHTJoinDoneMsg{Err: fmt.Errorf("room not found on dht: %w", err)}
		}

		cp := p2p.NewClientPeer(p2p.ClientConfig{
			LocalPort:  port,
			OfferToken: offerToken,
			Logger:     l,
		})

		ansToken, err := cp.Init(ctx)
		if err != nil {
			return DHTJoinDoneMsg{Err: fmt.Errorf("client init: %w", err)}
		}

		if err := signaler.PublishAnswer(ctx, room, ansToken); err != nil {
			l.Warn("Failed to announce answer to DHT: %v", err)
		}

		return DHTJoinDoneMsg{ClientPeer: cp, Room: room}
	}
}

func (a *App) handleJoinKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg.String() {
	case "tab", "down":
		if a.useDHT {
			a.focusIdx = (a.focusIdx + 1) % 3
		} else {
			a.focusIdx = (a.focusIdx + 1) % 2
		}
		a.updateFocus()
		return a, nil

	case "shift+tab", "up":
		if a.useDHT {
			a.focusIdx = (a.focusIdx - 1 + 3) % 3
		} else {
			a.focusIdx = (a.focusIdx - 1 + 2) % 2
		}
		a.updateFocus()
		return a, nil

	case "enter":
		if a.joinStep == JoinStepInputToken {
			port, _ := strconv.Atoi(a.portInput.Value())
			if port <= 0 {
				port = 25565
			}

			if a.useDHT {
				room := strings.ToUpper(strings.TrimSpace(a.roomInput.Value()))
				if room == "" {
					if a.focusIdx == 0 {
						a.focusIdx = 1
						a.updateFocus()
						return a, nil
					}
					a.showToast("Enter room code first", true)
					return a, nil
				}

				a.roomCode = room
				a.joinStep = JoinStepGathering
				a.portInput.Blur()
				a.roomInput.Blur()
				return a, startDHTJoinCmd(a.getDHTSignaler, a.log, room, port)
			} else {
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
	}

	if a.joinStep == JoinStepInputToken {
		if a.focusIdx == 0 {
			var cmd tea.Cmd
			a.portInput, cmd = a.portInput.Update(msg)
			cmds = append(cmds, cmd)
		} else if a.focusIdx == 1 {
			var cmd tea.Cmd
			if a.useDHT {
				a.roomInput, cmd = a.roomInput.Update(msg)
			} else {
				a.tokenInput, cmd = a.tokenInput.Update(msg)
			}
			cmds = append(cmds, cmd)
		}
	}

	return a, tea.Batch(cmds...)
}

func (a *App) renderJoinView() string {
	var b strings.Builder

	if a.useDHT {
		b.WriteString(TitleStyle.Render("PLAYP2P // JOIN ROOM (BITTORRENT DHT)"))
		b.WriteString("\n")
		b.WriteString(SubtitleStyle.Render("resolve host offer directly from BitTorrent DHT (BEP 44)"))
		b.WriteString("\n\n")

		b.WriteString("Local Loopback Port:\n")
		b.WriteString(a.portInput.View())
		b.WriteString("\n\n")

		b.WriteString("Room Code (from host, e.g. CRAFT-89):\n")
		b.WriteString(a.roomInput.View())
		b.WriteString("\n\n")

		switch a.joinStep {
		case JoinStepInputToken:
			if a.focusIdx == 2 {
				b.WriteString(ButtonActive.Render("[Enter] Connect to Room"))
			} else {
				b.WriteString(ButtonInactive.Render("[Enter] Connect to Room"))
			}
			b.WriteString("\n\n")

		case JoinStepGathering:
			b.WriteString(CardMutedStyle.Render("[ resolving room on BitTorrent DHT & connecting... ]"))
			b.WriteString("\n\n")
		}
	} else {
		b.WriteString(TitleStyle.Render("PLAYP2P // JOIN ROOM (MANUAL TOKEN)"))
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
	}

	if a.toast != "" {
		if a.toastIsErr {
			b.WriteString(ToastErrorStyle.Render(" " + a.toast + " "))
		} else {
			b.WriteString(ToastStyle.Render(" " + a.toast + " "))
		}
		b.WriteString("\n\n")
	}

	footer := fmt.Sprintf("%s Back/Blur  •  %s Switch Focus",
		KeyStyle.Render("[esc]"),
		KeyStyle.Render("Tab"),
	)
	b.WriteString(FooterStyle.Render(footer))

	return b.String()
}
