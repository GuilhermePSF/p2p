package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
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

// App is the root Bubbletea model for playp2p TUI.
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

	// UI State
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
		a.handleResize(msg)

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
		a.appendLog(msg.Entry)

	case tea.KeyMsg:
		if cmd, handled := a.handleGlobalKey(msg); handled {
			return a, cmd
		}

		// Delegate to active view handler
		switch a.currentView {
		case ViewMenu:
			return a.handleMenuKey(msg)
		case ViewHost:
			return a.handleHostKey(msg)
		case ViewJoin:
			return a.handleJoinKey(msg)
		case ViewDashboard:
			var cmd tea.Cmd
			a.viewport, cmd = a.viewport.Update(msg)
			cmds = append(cmds, cmd)
		}
	}

	return a, tea.Batch(cmds...)
}

func (a *App) handleResize(msg tea.WindowSizeMsg) {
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
}

func (a *App) appendLog(entry logger.LogEntry) {
	timeStr := entry.Timestamp.Format("15:04:05")
	line := fmt.Sprintf("%s [%s] %s", CardMutedStyle.Render(timeStr), entry.Level, entry.Message)
	a.logs = append(a.logs, line)
	if a.viewportReady {
		a.viewport.SetContent(strings.Join(a.logs, "\n"))
		a.viewport.GotoBottom()
	}
}

func (a *App) handleGlobalKey(msg tea.KeyMsg) (tea.Cmd, bool) {
	switch msg.String() {
	case "ctrl+c":
		a.cleanup()
		return tea.Quit, true
	case "q":
		if a.currentView == ViewMenu || a.currentView == ViewDashboard {
			a.cleanup()
			return tea.Quit, true
		}
	case "b":
		if a.currentView != ViewMenu {
			a.cleanup()
			a.currentView = ViewMenu
			return nil, true
		}
	case "c":
		if a.generatedToken != "" {
			_ = clipboard.WriteAll(a.generatedToken)
			a.toast = "Token copied to clipboard!"
			a.toastExpires = time.Now().Add(3 * time.Second)
			return tea.Tick(3*time.Second, func(t time.Time) tea.Msg {
				return ClearToastMsg{}
			}), true
		}
	}
	return nil, false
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
	var content string
	switch a.currentView {
	case ViewMenu:
		content = a.renderMenuView()
	case ViewHost:
		content = a.renderHostView()
	case ViewJoin:
		content = a.renderJoinView()
	case ViewDashboard:
		content = a.renderDashboardView()
	}
	return AppStyle.Render(content)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
