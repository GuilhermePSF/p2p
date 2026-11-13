package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"playp2p/internal/dht"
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

type HostStep int

const (
	HostStepInputPort HostStep = iota
	HostStepGathering
	HostStepOfferReady
	HostStepConnecting
)

type JoinStep int

const (
	JoinStepInputToken JoinStep = iota
	JoinStepGathering
	JoinStepConnected
)

type HostOfferReadyMsg struct {
	Token string
	Err   error
}

type HostAnswerConnectedMsg struct {
	Err error
}

type JoinAnswerReadyMsg struct {
	Token string
	Err   error
}

type DHTHostOfferReadyMsg struct {
	Token string
	Room  string
	Err   error
}

type DHTJoinDoneMsg struct {
	ClientPeer *p2p.ClientPeer
	Room       string
	Err        error
}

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
	dhtSignaler *dht.RoomSignaler
	isHost      bool
	useDHT      bool
	roomCode    string

	hostStep HostStep
	joinStep JoinStep

	// Inputs
	portInput   textinput.Model
	tokenInput  textinput.Model
	answerInput textinput.Model
	roomInput   textinput.Model

	// Viewport
	viewport      viewport.Model
	viewportReady bool
	logs          []string

	// UI State
	generatedToken string
	focusIdx       int
	toast          string
	toastIsErr     bool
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
	pi.Width = 10
	pi.Prompt = "> "

	ti := textinput.New()
	ti.Placeholder = "paste P2P-OFFER-... here"
	ti.Width = 60
	ti.Prompt = "> "

	ai := textinput.New()
	ai.Placeholder = "paste P2P-ANSWER-... here"
	ai.Width = 60
	ai.Prompt = "> "

	ri := textinput.New()
	ri.Placeholder = "e.g. CRAFT-89 (auto if blank)"
	ri.Width = 35
	ri.Prompt = "> "

	return &App{
		currentView: ViewMenu,
		log:         l,
		portInput:   pi,
		tokenInput:  ti,
		answerInput: ai,
		roomInput:   ri,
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

func (a *App) isInputFocused() bool {
	return a.portInput.Focused() || a.tokenInput.Focused() || a.answerInput.Focused() || a.roomInput.Focused()
}

func (a *App) showToast(msg string, isErr bool) {
	a.toast = msg
	a.toastIsErr = isErr
	a.toastExpires = time.Now().Add(3 * time.Second)
}

func (a *App) getDHTSignaler() (*dht.RoomSignaler, error) {
	if a.dhtSignaler != nil {
		return a.dhtSignaler, nil
	}
	signaler, err := dht.NewRoomSignaler(a.log)
	if err != nil {
		return nil, err
	}
	a.dhtSignaler = signaler
	return signaler, nil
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

	case HostOfferReadyMsg:
		if msg.Err != nil {
			a.hostStep = HostStepInputPort
			a.showToast(fmt.Sprintf("Offer generation error: %v", msg.Err), true)
			return a, nil
		}
		a.generatedToken = msg.Token
		_ = clipboard.WriteAll(msg.Token)
		a.hostStep = HostStepOfferReady
		a.focusIdx = 0 // Focus on [ Copy Offer Token ] button
		a.updateFocus()
		a.showToast("Offer copied to clipboard! Send to player.", false)
		return a, nil

	case DHTHostOfferReadyMsg:
		if msg.Err != nil {
			a.hostStep = HostStepInputPort
			a.showToast(fmt.Sprintf("DHT Host error: %v", msg.Err), true)
			return a, nil
		}
		a.generatedToken = msg.Room
		a.roomCode = msg.Room
		_ = clipboard.WriteAll(msg.Room)
		a.hostStep = HostStepOfferReady
		a.focusIdx = 0
		a.updateFocus()
		a.showToast("Room "+msg.Room+" code copied to clipboard!", false)
		return a, waitForDHTAnswerCmd(a.dhtSignaler, msg.Room, a.hostPeer)

	case DHTJoinDoneMsg:
		if msg.Err != nil {
			a.joinStep = JoinStepInputToken
			a.showToast(fmt.Sprintf("DHT Join error: %v", msg.Err), true)
			return a, nil
		}
		a.clientPeer = msg.ClientPeer
		a.stats = msg.ClientPeer.Stats()
		a.joinStep = JoinStepConnected
		a.currentView = ViewDashboard
		a.showToast("Connected to room "+msg.Room+"!", false)
		return a, nil

	case HostAnswerConnectedMsg:
		if msg.Err != nil {
			a.hostStep = HostStepOfferReady
			a.showToast(fmt.Sprintf("Connection error: %v", msg.Err), true)
			return a, nil
		}
		a.hostStep = HostStepConnecting
		a.currentView = ViewDashboard
		a.showToast("Tunnel connected!", false)
		return a, nil

	case JoinAnswerReadyMsg:
		if msg.Err != nil {
			a.joinStep = JoinStepInputToken
			a.showToast(fmt.Sprintf("Answer generation error: %v", msg.Err), true)
			return a, nil
		}
		a.generatedToken = msg.Token
		_ = clipboard.WriteAll(msg.Token)
		a.joinStep = JoinStepConnected
		a.currentView = ViewDashboard
		a.showToast("Answer copied to clipboard! Send it to Host.", false)
		return a, nil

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
	var levelTag string
	switch entry.Level {
	case "INFO":
		levelTag = lipglossNewStyle(ColorAccent, "[INFO]")
	case "P2P":
		levelTag = lipglossNewStyle(ColorSuccess, "[P2P ]")
	case "CONN":
		levelTag = lipglossNewStyle(ColorWarning, "[CONN]")
	case "WARN":
		levelTag = lipglossNewStyle(ColorWarning, "[WARN]")
	case "ERROR":
		levelTag = lipglossNewStyle(ColorDanger, "[ERR ]")
	default:
		levelTag = fmt.Sprintf("[%s]", entry.Level)
	}
	line := fmt.Sprintf("%s %s %s", CardMutedStyle.Render(timeStr), levelTag, entry.Message)
	a.logs = append(a.logs, line)
	if a.viewportReady {
		a.viewport.SetContent(strings.Join(a.logs, "\n"))
		a.viewport.GotoBottom()
	}
}

func lipglossNewStyle(fg lipgloss.TerminalColor, text string) string {
	return CardValueStyle.Copy().Foreground(fg).Render(text)
}

func (a *App) handleGlobalKey(msg tea.KeyMsg) (tea.Cmd, bool) {
	switch msg.String() {
	case "ctrl+c":
		a.cleanup()
		return tea.Quit, true

	case "ctrl+y":
		target := a.generatedToken
		if a.useDHT && a.roomCode != "" {
			target = a.roomCode
		}
		if target != "" {
			_ = clipboard.WriteAll(target)
			a.showToast("Copied to clipboard!", false)
			return tea.Tick(2*time.Second, func(t time.Time) tea.Msg {
				return ClearToastMsg{}
			}), true
		}

	case "esc":
		if a.isInputFocused() {
			a.portInput.Blur()
			a.tokenInput.Blur()
			a.answerInput.Blur()
			a.roomInput.Blur()
			return nil, true
		}
		if a.currentView != ViewMenu {
			a.cleanup()
			a.currentView = ViewMenu
			return nil, true
		}

	case "q":
		if !a.isInputFocused() && (a.currentView == ViewMenu || a.currentView == ViewDashboard) {
			a.cleanup()
			return tea.Quit, true
		}

	case "c":
		target := a.generatedToken
		if a.useDHT && a.roomCode != "" {
			target = a.roomCode
		}
		if !a.isInputFocused() && target != "" {
			_ = clipboard.WriteAll(target)
			a.showToast("Copied to clipboard!", false)
			return tea.Tick(2*time.Second, func(t time.Time) tea.Msg {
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
	a.roomInput.Blur()

	if a.currentView == ViewHost {
		if a.hostStep == HostStepInputPort {
			if a.focusIdx == 0 {
				a.portInput.Focus()
			} else if a.focusIdx == 1 && a.useDHT {
				a.roomInput.Focus()
			}
		} else if a.hostStep == HostStepOfferReady && !a.useDHT {
			if a.focusIdx == 1 {
				a.answerInput.Focus()
			}
		}
	} else if a.currentView == ViewJoin {
		if a.focusIdx == 0 {
			a.portInput.Focus()
		} else if a.focusIdx == 1 {
			if a.useDHT {
				a.roomInput.Focus()
			} else {
				a.tokenInput.Focus()
			}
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
	if a.dhtSignaler != nil {
		_ = a.dhtSignaler.Close()
		a.dhtSignaler = nil
	}
	a.stats = nil
	a.generatedToken = ""
	a.roomCode = ""
	a.hostStep = HostStepInputPort
	a.joinStep = JoinStepInputToken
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
