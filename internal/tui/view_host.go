package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	tea "github.com/charmbracelet/bubbletea"
	"playp2p/internal/dht"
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

func startDHTHostOfferCmd(hp *p2p.HostPeer, getSignaler func() (*dht.RoomSignaler, error), room string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()

		token, err := hp.Init(ctx)
		if err != nil {
			return DHTHostOfferReadyMsg{Err: fmt.Errorf("host init: %w", err)}
		}

		signaler, err := getSignaler()
		if err != nil {
			return DHTHostOfferReadyMsg{Err: fmt.Errorf("dht init: %w", err)}
		}

		if err := signaler.PublishOffer(ctx, room, token); err != nil {
			return DHTHostOfferReadyMsg{Err: fmt.Errorf("publish offer to dht: %w", err)}
		}

		return DHTHostOfferReadyMsg{Token: token, Room: room}
	}
}

func waitForDHTAnswerCmd(signaler *dht.RoomSignaler, room string, hp *p2p.HostPeer) tea.Cmd {
	return func() tea.Msg {
		if signaler == nil {
			return HostAnswerConnectedMsg{Err: fmt.Errorf("dht signaler unavailable")}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		ans, err := signaler.WaitForAnswer(ctx, room)
		if err != nil {
			return HostAnswerConnectedMsg{Err: err}
		}
		err = hp.ConnectRemoteAnswer(ans)
		return HostAnswerConnectedMsg{Err: err}
	}
}

func (a *App) handleHostKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg.String() {
	case "tab", "down":
		if a.useDHT {
			if a.hostStep == HostStepInputPort {
				a.focusIdx = (a.focusIdx + 1) % 3
				a.updateFocus()
				return a, nil
			} else if a.hostStep == HostStepOfferReady {
				a.focusIdx = 0
				a.updateFocus()
				return a, nil
			}
		} else {
			if a.hostStep == HostStepOfferReady {
				a.focusIdx = (a.focusIdx + 1) % 3
				a.updateFocus()
				return a, nil
			}
		}
	case "shift+tab", "up":
		if a.useDHT {
			if a.hostStep == HostStepInputPort {
				a.focusIdx = (a.focusIdx - 1 + 3) % 3
				a.updateFocus()
				return a, nil
			} else if a.hostStep == HostStepOfferReady {
				a.focusIdx = 0
				a.updateFocus()
				return a, nil
			}
		} else {
			if a.hostStep == HostStepOfferReady {
				a.focusIdx = (a.focusIdx - 1 + 3) % 3
				a.updateFocus()
				return a, nil
			}
		}
	case " ":
		// Space on focused copy button
		if a.hostStep == HostStepOfferReady && a.focusIdx == 0 {
			target := a.generatedToken
			if a.useDHT && a.roomCode != "" {
				target = a.roomCode
			}
			if target != "" {
				_ = clipboard.WriteAll(target)
				if a.useDHT {
					a.showToast("Room code copied to clipboard!", false)
				} else {
					a.showToast("Offer copied to clipboard!", false)
				}
			}
			if !a.useDHT {
				a.focusIdx = 1
				a.updateFocus()
			}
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
			a.roomInput.Blur()

			if a.useDHT {
				room := strings.ToUpper(strings.TrimSpace(a.roomInput.Value()))
				if room == "" {
					room = dht.GenerateRandomRoomCode()
				}
				a.roomCode = room
				return a, startDHTHostOfferCmd(hp, a.getDHTSignaler, room)
			}
			return a, generateHostOfferCmd(hp)
		} else if a.hostStep == HostStepOfferReady {
			if a.focusIdx == 0 {
				// Copy button activated
				target := a.generatedToken
				if a.useDHT && a.roomCode != "" {
					target = a.roomCode
				}
				if target != "" {
					_ = clipboard.WriteAll(target)
					if a.useDHT {
						a.showToast("Room code copied to clipboard!", false)
					} else {
						a.showToast("Offer copied to clipboard!", false)
					}
				}
				if !a.useDHT {
					a.focusIdx = 1
					a.updateFocus()
				}
				return a, nil
			}
			if !a.useDHT {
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
	}

	if a.hostStep == HostStepInputPort {
		if a.focusIdx == 0 {
			var cmd tea.Cmd
			a.portInput, cmd = a.portInput.Update(msg)
			cmds = append(cmds, cmd)
		} else if a.focusIdx == 1 && a.useDHT {
			var cmd tea.Cmd
			a.roomInput, cmd = a.roomInput.Update(msg)
			cmds = append(cmds, cmd)
		}
	} else if a.hostStep == HostStepOfferReady && !a.useDHT {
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

	if a.useDHT {
		b.WriteString(TitleStyle.Render("PLAYP2P // HOST ROOM (BITTORRENT DHT)"))
		b.WriteString("\n")
		b.WriteString(SubtitleStyle.Render("decentralized zero-relay discovery via Mainline DHT (BEP 44)"))
		b.WriteString("\n\n")

		b.WriteString("Local Game Port:\n")
		b.WriteString(a.portInput.View())
		b.WriteString("\n\n")

		switch a.hostStep {
		case HostStepInputPort:
			b.WriteString("Custom Room Code (Optional, leave blank to auto-generate):\n")
			b.WriteString(a.roomInput.View())
			b.WriteString("\n\n")

			if a.focusIdx == 2 {
				b.WriteString(ButtonActive.Render("[Enter] Create Room on DHT"))
			} else {
				b.WriteString(ButtonInactive.Render("[Enter] Create Room on DHT"))
			}
			b.WriteString("\n\n")

		case HostStepGathering:
			b.WriteString(CardMutedStyle.Render("[ announcing room on BitTorrent DHT & gathering ICE candidates... ]"))
			b.WriteString("\n\n")

		case HostStepOfferReady:
			b.WriteString(BadgeConnected.Render(" ROOM ACTIVE "))
			b.WriteString("\n\n")

			b.WriteString("Room Code (share with your friend):\n")
			b.WriteString(BadgeOffer.Render(" " + a.roomCode + " "))
			b.WriteString("\n\n")

			if a.focusIdx == 0 {
				b.WriteString(ButtonActive.Render("[ Copy Room Code ]"))
				b.WriteString(KeyStyle.Render(" <- focused (press Enter, Space, or [c])"))
			} else {
				b.WriteString(ButtonInactive.Render("[ Copy Room Code ]"))
			}
			b.WriteString("\n\n")

			b.WriteString(CardMutedStyle.Render("[ waiting for player to join on BitTorrent DHT... ]\n"))
			b.WriteString(CardMutedStyle.Render("Direct P2P tunnel will connect automatically once player enters room code."))
			b.WriteString("\n\n")

		case HostStepConnecting:
			b.WriteString(CardMutedStyle.Render("[ player joined! establishing direct P2P tunnel... ]"))
			b.WriteString("\n\n")
		}
	} else {
		b.WriteString(TitleStyle.Render("PLAYP2P // HOST ROOM (MANUAL TOKEN)"))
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
	}

	if a.toast != "" {
		if a.toastIsErr {
			b.WriteString(ToastErrorStyle.Render(" " + a.toast + " "))
		} else {
			b.WriteString(ToastStyle.Render(" " + a.toast + " "))
		}
		b.WriteString("\n\n")
	}

	footer := fmt.Sprintf("%s Back/Blur  •  %s Switch Focus  •  %s Yank Room/Token",
		KeyStyle.Render("[esc]"),
		KeyStyle.Render("Tab"),
		KeyStyle.Render("[ctrl+y]"),
	)
	b.WriteString(FooterStyle.Render(footer))

	return b.String()
}
