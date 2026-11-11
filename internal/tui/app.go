package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"playp2p/internal/logger"
	"playp2p/internal/p2p"
)

type ViewType int

const (
	ViewMenu ViewType = iota
	ViewHost
	ViewJoin
	ViewDashboard
)

type LogMsg struct {
	Entry logger.LogEntry
}

type StatsTickMsg struct {
	Time time.Time
}

type ClearToastMsg struct{}

type App struct {
	currentView ViewType
	log         *logger.Logger
	hostPeer    *p2p.HostPeer
	clientPeer  *p2p.ClientPeer
	stats       *p2p.StatsTracker
	isHost      bool

	// Inputs
	portInput   textinput.Model
	tokenInput  textinput.Model
	answerInput textinput.Model

	// Viewport
	viewport      viewport.Model
	viewportReady bool
	logs          []string

	// State
	generatedToken string
	focusIdx       int
	toast          string
	toastExpires   time.Time
	width          int
	height         int
	prog           *tea.Program
}

func NewApp() *App {
	l := logger.DefaultLogger

	pi := textinput.New()
	pi.Placeholder = "25565"
	pi.SetValue("25565")
	pi.Width = 15

	ti := textinput.New()
	ti.Placeholder = "Paste P2P-OFFER-... here"
	ti.Width = 50

	ai := textinput.New()
	ai.Placeholder = "Paste P2P-ANSWER-... here"
	ai.Width = 50

	return &App{
		currentView: ViewMenu,
		log:         l,
		portInput:   pi,
		tokenInput:  ti,
		answerInput: ai,
		width:       80,
		height:      24,
		logs:        make([]string, 0),
	}
}

func (a *App) SetProgram(p *tea.Program) {
	a.prog = p
	a.log.Subscribe(func(entry logger.LogEntry) {
		p.Send(LogMsg{Entry: entry})
	})
}

func (a *App) Init() tea.Cmd {
	return tea.Batch(
		textinput.Blink,
		a.tickStats(),
	)
}

func (a *App) tickStats() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return StatsTickMsg{Time: t}
	})
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width = msg.Width
		a.height = msg.Height
		vpWidth := msg.Width - 6
		if vpWidth < 40 {
			vpWidth = 40
		}
		vpHeight := msg.Height - 12
		if vpHeight < 5 {
			vpHeight = 5
		}
		if !a.viewportReady {
			a.viewport = viewport.New(vpWidth, vpHeight)
			a.viewportReady = true
		} else {
			a.viewport.Width = vpWidth
			a.viewport.Height = vpHeight
		}

	case StatsTickMsg:
		if a.stats != nil {
			a.stats.Tick()
		}
		cmds = append(cmds, a.tickStats())

	case ClearToastMsg:
		if time.Now().After(a.toastExpires) {
			a.toast = ""
		}

	case LogMsg:
		timeStr := msg.Entry.Timestamp.Format("15:04:05")
		line := fmt.Sprintf("%s [%s] %s", CardMutedStyle.Render(timeStr), msg.Entry.Level, msg.Entry.Message)
		a.logs = append(a.logs, line)
		if a.viewportReady {
			a.viewport.SetContent(strings.Join(a.logs, "\n"))
			a.viewport.GotoBottom()
		}

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c":
			a.cleanup()
			return a, tea.Quit
		case "q":
			if a.currentView == ViewMenu || a.currentView == ViewDashboard {
				a.cleanup()
				return a, tea.Quit
			}
		case "b":
			if a.currentView != ViewMenu {
				a.cleanup()
				a.currentView = ViewMenu
				return a, nil
			}
		case "c":
			if a.generatedToken != "" {
				_ = clipboard.WriteAll(a.generatedToken)
				a.toast = "Token copied to clipboard!"
				a.toastExpires = time.Now().Add(3 * time.Second)
				cmds = append(cmds, tea.Tick(3*time.Second, func(t time.Time) tea.Msg {
					return ClearToastMsg{}
				}))
			}
		}
	}

	// View specific navigation
	switch a.currentView {
	case ViewMenu:
		if key, ok := msg.(tea.KeyMsg); ok {
			switch key.String() {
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
		}

	case ViewHost:
		if key, ok := msg.(tea.KeyMsg); ok {
			switch key.String() {
			case "tab", "down":
				a.focusIdx = (a.focusIdx + 1) % 3
				a.updateFocus()
			case "shift+tab", "up":
				a.focusIdx = (a.focusIdx - 1 + 3) % 3
				a.updateFocus()
			case "enter":
				if a.focusIdx == 0 || a.focusIdx == 1 {
					// Generate offer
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
					// Submit answer
					ans := strings.TrimSpace(a.answerInput.Value())
					if ans != "" && a.hostPeer != nil {
						_ = a.hostPeer.ConnectRemoteAnswer(ans)
						a.currentView = ViewDashboard
					}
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

	case ViewJoin:
		if key, ok := msg.(tea.KeyMsg); ok {
			switch key.String() {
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

	case ViewDashboard:
		var cmd tea.Cmd
		a.viewport, cmd = a.viewport.Update(msg)
		cmds = append(cmds, cmd)
	}

	return a, tea.Batch(cmds...)
}

func (a *App) updateFocus() {
	a.portInput.Blur()
	a.tokenInput.Blur()
	a.answerInput.Blur()
	if a.currentView == ViewHost {
		if a.focusIdx == 0 {
			a.portInput.Focus()
		} else if a.focusIdx == 2 {
			a.answerInput.Focus()
		}
	} else if a.currentView == ViewJoin {
		if a.focusIdx == 0 {
			a.portInput.Focus()
		} else if a.focusIdx == 1 {
			a.tokenInput.Focus()
		}
	}
}

func (a *App) cleanup() {
	if a.hostPeer != nil {
		_ = a.hostPeer.Close()
		a.hostPeer = nil
	}
	if a.clientPeer != nil {
		_ = a.clientPeer.Close()
		a.clientPeer = nil
	}
	a.stats = nil
	a.generatedToken = ""
}

func (a *App) View() string {
	var b strings.Builder

	switch a.currentView {
	case ViewMenu:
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

	case ViewHost:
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

	case ViewJoin:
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

	case ViewDashboard:
		var modeBadge string
		if a.isHost {
			modeBadge = BadgeHost.Render(" HOST ")
		} else {
			modeBadge = BadgePlayer.Render(" PLAYER ")
		}

		snap := p2p.StatsSnapshot{}
		if a.stats != nil {
			snap = a.stats.Snapshot()
		}

		pingBadge := BadgeConnected.Render(fmt.Sprintf(" ⚡ %d ms ", snap.PingMs))
		statusBadge := BadgeConnecting.Render(fmt.Sprintf(" %s ", snap.Status))
		if snap.Status == "connected" {
			statusBadge = BadgeConnected.Render(" CONNECTED ")
		}

		header := lipgloss.JoinHorizontal(lipgloss.Center, modeBadge, " ", statusBadge, " ", pingBadge)
		if a.toast != "" {
			header = lipgloss.JoinHorizontal(lipgloss.Center, header, "  ", ToastStyle.Render(a.toast))
		}
		b.WriteString(header)
		b.WriteString("\n\n")

		if !a.isHost && a.generatedToken != "" {
			b.WriteString(fmt.Sprintf("Your Answer Token (Send to Host - Press %s to copy):\n", KeyStyle.Render("[c]")))
			b.WriteString(CardMutedStyle.Render(fmt.Sprintf("%s...\n\n", a.generatedToken[:min(50, len(a.generatedToken))])))
		}

		metrics := fmt.Sprintf(
			"Ping: %s | Active: %d | Up: %s (%s) | Down: %s (%s)",
			CardValueStyle.Render(fmt.Sprintf("%d ms", snap.PingMs)),
			snap.ActiveConns,
			CardValueStyle.Render(p2p.FormatBytes(snap.UpstreamBytes)),
			CardMutedStyle.Render(p2p.FormatRate(snap.UpstreamRate)),
			CardValueStyle.Render(p2p.FormatBytes(snap.DownstreamBytes)),
			CardMutedStyle.Render(p2p.FormatRate(snap.DownstreamRate)),
		)
		b.WriteString(metrics)
		b.WriteString("\n\n")

		b.WriteString(CardTitleStyle.Render("📜 Live Real-Time Logs\n"))
		b.WriteString(a.viewport.View())
		b.WriteString("\n")

		footer := fmt.Sprintf("%s Copy Token  •  %s Stop & Back  •  %s Quit",
			KeyStyle.Render("[c]"),
			KeyStyle.Render("[b]"),
			KeyStyle.Render("[q]"),
		)
		b.WriteString(FooterStyle.Render(footer))
	}

	return AppStyle.Render(b.String())
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
