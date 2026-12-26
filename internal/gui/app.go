package gui

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/GuilhermePSF/p2p/internal/facade"
	"github.com/GuilhermePSF/p2p/internal/logger"
	"github.com/GuilhermePSF/p2p/internal/signaling"
	"github.com/atotto/clipboard"
	"github.com/hajimehoshi/ebiten/v2"
)

type uiPhase int

const (
	phaseIdle uiPhase = iota
	phaseConnecting
	phaseConfirming
	phaseConnected
	phaseFailed
)

type inputField int

const (
	fieldNone inputField = -1
	fieldPort inputField = iota
	fieldRoom
	fieldPass
)

type rect struct{ x, y, w, h int }

func (r rect) contains(px, py int) bool {
	return px >= r.x && px < r.x+r.w && py >= r.y && py < r.y+r.h
}

const (
	drawerYUp   = 80
	drawerYDown = 146
	defaultPort = "25565"

	durDrawerSlide  = 0.22
	durConfirmCable = 0.26
	durConfirmBeat  = 0.35
	durPulseCycle   = 1.4
	durPulsePause   = 2.6
	durCopyFlash    = 1.2
)

var (
	rectMuteBtn   = rect{screenW - 20, 4, 16, 15}
	rectTabHost   = rect{19, 92, 34, 12}
	rectTabJoin   = rect{53, 92, 34, 12}
	rectShareIdle = rect{222, 91, 16, 14}
	rectInPort    = rect{18, 116, 48, 13}
	rectInRoom    = rect{72, 116, 74, 13}
	rectCopyRoom  = rect{146, 116, 14, 13}
	rectInPass    = rect{166, 116, 57, 13}
	rectEyePass   = rect{223, 116, 15, 13}
	rectCTA       = rect{66, 136, 124, 17}

	// Shared bottom icon bar coordinates for both waiting and connected states.
	rectBarCopy  = rect{18, 130, 18, 14}
	rectBarShare = rect{40, 130, 18, 14}
	rectBarClose = rect{screenW - 38, 130, 20, 14}
)

type opResult struct {
	err error
}

type guiApp struct {
	engine facade.Engine
	log    *logger.Logger
	evCh   <-chan facade.Event
	unsub  func()
	sfx    *soundBank

	fb  canvas
	img *ebiten.Image

	phase    uiPhase
	joinTab  bool
	focus    inputField
	editor   textEditor
	showPass bool

	draggingSel    bool
	lastClickAt    float64
	lastClickField inputField
	viewStart      [3]int

	portText string
	roomText string
	passText string
	errMsg   string

	activeRoom string
	activePort int
	activePass string
	rttMs      int64
	rxKBps     float64
	txKBps     float64

	now        float64
	drawerT    float64
	sceneY     float64
	cableFrac  float64
	phaseTimer float64
	pulseTimer float64
	copyTimer  float64
	shareTimer float64
	caretTimer float64

	cancelOp context.CancelFunc
	opDone   chan opResult
	closing  bool

	lastTick  time.Time
	syncTimer float64
	hoverX    int
	hoverY    int
}

func newGUIApp(engine facade.Engine) *guiApp {
	evCh, unsub := engine.Subscribe()
	return &guiApp{
		engine:   engine,
		log:      logger.DefaultLogger,
		evCh:     evCh,
		unsub:    unsub,
		sfx:      newSoundBank(logger.DefaultLogger),
		img:      ebiten.NewImage(screenW, screenH),
		phase:    phaseIdle,
		focus:    fieldNone,
		portText: defaultPort,
		roomText: signaling.GenerateRandomRoomCode(),
		sceneY:   18,
		lastTick: time.Now(),
	}
}

func (a *guiApp) logDebug(format string, args ...any) {
	if a.log != nil {
		a.log.Debug(format, args...)
	}
}

func (a *guiApp) close() {
	if a.closing {
		return
	}
	a.closing = true
	a.cancelActiveOp()
	a.sfx.close()
	if a.unsub != nil {
		a.unsub()
		a.unsub = nil
	}
	if err := a.engine.Shutdown(); err != nil {
		a.logDebug("GUI engine shutdown: %v", err)
	}
}

func (a *guiApp) cancelActiveOp() {
	if a.cancelOp != nil {
		a.cancelOp()
		a.cancelOp = nil
	}
	a.opDone = nil
}

func (a *guiApp) Layout(_, _ int) (w, h int) {
	return screenW, screenH
}

func (a *guiApp) Update() error {
	if ebiten.IsWindowBeingClosed() {
		a.close()
		return ebiten.Termination
	}

	now := time.Now()
	dt := now.Sub(a.lastTick).Seconds()
	a.lastTick = now
	if dt <= 0 || dt > 0.1 {
		dt = 1.0 / 60.0
	}
	a.now += dt
	a.caretTimer += dt
	a.copyTimer = math.Max(0, a.copyTimer-dt)
	a.shareTimer = math.Max(0, a.shareTimer-dt)

	a.hoverX, a.hoverY = ebiten.CursorPosition()

	a.drainEngineEvents()
	a.syncStatusPeriodically(dt)
	a.pollOpResult()
	a.handleInput()
	a.updateAnimations(dt)

	return nil
}

// syncStatusPeriodically recovers cleanly if a burst ever causes broadcaster to drop an event.
func (a *guiApp) syncStatusPeriodically(dt float64) {
	if a.phase != phaseConnecting && a.phase != phaseConnected {
		a.syncTimer = 0
		return
	}
	a.syncTimer += dt
	if a.syncTimer < 0.5 {
		return
	}
	a.syncTimer = 0
	st := a.engine.Status()
	a.rttMs = st.RTTMs
	a.rxKBps = st.RXRateKBps
	a.txKBps = st.TXRateKBps
	if st.Room != "" {
		a.activeRoom = st.Room
	}
	if st.TargetPort > 0 {
		a.activePort = st.TargetPort
	}
	if a.phase == phaseConnecting && st.Connected {
		a.applyEvent(&facade.Event{Type: "connected", State: st})
	} else if a.phase == phaseConnected && !st.Connected {
		a.applyEvent(&facade.Event{Type: "disconnected", State: st})
	}
}

func (a *guiApp) drainEngineEvents() {
	for {
		select {
		case ev, ok := <-a.evCh:
			if !ok {
				return
			}
			a.applyEvent(&ev)
		default:
			return
		}
	}
}

func (a *guiApp) applyEvent(ev *facade.Event) {
	st := ev.State
	if st.Room != "" {
		a.activeRoom = st.Room
	}
	if st.TargetPort > 0 {
		a.activePort = st.TargetPort
	}
	a.rttMs = st.RTTMs
	a.rxKBps = st.RXRateKBps
	a.txKBps = st.TXRateKBps

	switch ev.Type {
	case "connected":
		if a.phase == phaseConnecting {
			a.phase = phaseConfirming
			a.phaseTimer = 0
			a.pulseTimer = 0
			a.errMsg = ""
			a.sfx.play(sfxConnect)
		}
	case "disconnected":
		if a.phase == phaseConnected || a.phase == phaseConfirming {
			if a.joinTab {
				a.setFailed("CONNECTION LOST")
			} else {
				a.phase = phaseConnecting
				a.cableFrac = 0.5
				a.phaseTimer = 0
			}
		}
	}
}

func (a *guiApp) pollOpResult() {
	if a.opDone == nil {
		return
	}
	select {
	case res := <-a.opDone:
		a.opDone = nil
		a.cancelOp = nil
		if res.err != nil {
			a.setFailed(shortError(res.err))
		}
	default:
	}
}

func (a *guiApp) setFailed(msg string) {
	a.phase = phaseFailed
	a.errMsg = msg
	a.phaseTimer = 0
	a.cableFrac = 0
	a.sfx.play(sfxFail)
}

func (a *guiApp) startAction() {
	port, err := parsePort(a.portText)
	if err != nil {
		a.setFailed(err.Error())
		return
	}
	room := strings.TrimSpace(a.roomText)
	if !a.joinTab && room == "" {
		room = signaling.GenerateRandomRoomCode()
		a.roomText = room
	} else {
		san, err := signaling.SanitizeRoomCode(room)
		if err != nil {
			a.setFailed("INVALID ROOM")
			return
		}
		room = san
		a.roomText = san
	}

	a.cancelActiveOp()
	ctx, cancel := context.WithCancel(context.Background())
	a.cancelOp = cancel
	done := make(chan opResult, 1)
	a.opDone = done

	a.errMsg = ""
	a.focus = fieldNone
	a.draggingSel = false
	a.phase = phaseConnecting
	a.phaseTimer = 0
	a.pulseTimer = 0
	a.activeRoom = room
	a.activePort = port
	a.activePass = a.passText
	a.sfx.play(sfxStart)

	join := a.joinTab
	pass := a.passText
	go func() {
		if join {
			_, callErr := a.engine.Join(ctx, facade.JoinConfig{
				LocalPort: port,
				RoomCode:  room,
				Password:  pass,
			})
			done <- opResult{err: callErr}
			return
		}
		_, callErr := a.engine.Host(ctx, facade.HostConfig{
			TargetPort: port,
			RoomCode:   room,
			Password:   pass,
		})
		done <- opResult{err: callErr}
	}()
}

func (a *guiApp) disconnectToIdle() {
	a.cancelActiveOp()
	if err := a.engine.Disconnect(context.Background()); err != nil {
		a.setFailed("DISCONNECT ERR")
		return
	}
	a.phase = phaseIdle
	a.errMsg = ""
	a.cableFrac = 0
	a.phaseTimer = 0
	a.sfx.play(sfxClick)
}

func (a *guiApp) currentRoom() string {
	if a.phase == phaseIdle || a.phase == phaseFailed {
		return strings.TrimSpace(a.roomText)
	}
	if a.activeRoom != "" {
		return a.activeRoom
	}
	return strings.TrimSpace(a.roomText)
}

func (a *guiApp) currentPass() string {
	if a.phase == phaseIdle || a.phase == phaseFailed {
		return a.passText
	}
	return a.activePass
}

func (a *guiApp) copyText(val string, isInvite bool) {
	if val == "" {
		return
	}
	if err := clipboard.WriteAll(val); err != nil {
		a.logDebug("GUI clipboard write: %v", err)
		return
	}
	if isInvite {
		a.shareTimer = durCopyFlash
	} else {
		a.copyTimer = durCopyFlash
	}
	a.sfx.play(sfxCopy)
}

func (a *guiApp) copyRoomCode() {
	a.copyText(a.currentRoom(), false)
}

func (a *guiApp) copyInvite() {
	a.copyText(formatInvite(a.currentRoom(), a.currentPass()), true)
}

func (a *guiApp) copyFocusedOrRoom() {
	switch a.focus {
	case fieldPort:
		a.copyText(a.editor.selectedText(a.portText), false)
	case fieldPass:
		a.copyText(a.editor.selectedText(a.passText), false)
	case fieldRoom:
		a.copyText(a.editor.selectedText(a.roomText), false)
	case fieldNone:
		a.copyRoomCode()
	}
}

func (a *guiApp) updateAnimations(dt float64) {
	a.phaseTimer += dt
	a.pulseTimer += dt

	targetDrawer := 0.0
	targetSceneY := 18.0

	switch a.phase {
	case phaseIdle, phaseFailed:
		targetDrawer = 0.0
		targetSceneY = 18.0
		a.cableFrac = 0
	case phaseConnecting:
		targetDrawer = 1.0
		targetSceneY = 28.0
		a.cableFrac = approach(a.cableFrac, 0.5, dt*2.4)
	case phaseConfirming:
		targetDrawer = 1.0
		targetSceneY = 34.0
		t := clamp01(a.phaseTimer / durConfirmCable)
		a.cableFrac = 0.5 + 0.5*easeOutCubic(t)
		if a.phaseTimer >= durConfirmCable+durConfirmBeat {
			a.phase = phaseConnected
			a.phaseTimer = 0
			a.pulseTimer = 0
		}
	case phaseConnected:
		targetDrawer = 1.0
		targetSceneY = 34.0
		a.cableFrac = 1.0
	}

	a.drawerT = approach(a.drawerT, targetDrawer, dt/durDrawerSlide)
	a.sceneY += (targetSceneY - a.sceneY) * clamp01(dt*12)
}

func formatInvite(room, pass string) string {
	r := strings.TrimSpace(room)
	if r == "" {
		return ""
	}
	if pass == "" {
		return fmt.Sprintf("Room: %s", r)
	}
	return fmt.Sprintf("Room: %s | Password: %s", r, pass)
}

func parsePort(raw string) (int, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 25565, nil
	}
	p, err := strconv.Atoi(s)
	if err != nil || p < 1 || p > 65535 {
		return 0, fmt.Errorf("INVALID PORT")
	}
	return p, nil
}

func shortError(err error) string {
	s := strings.ToLower(err.Error())
	switch {
	case strings.Contains(s, "not found"):
		return "ROOM NOT FOUND"
	case strings.Contains(s, "cancel"):
		return "CANCELED"
	case strings.Contains(s, "invalid"):
		return "INVALID ROOM"
	case strings.Contains(s, "timeout"), strings.Contains(s, "deadline"):
		return "TIMED OUT"
	default:
		return "CONNECTION FAILED"
	}
}

func formatRate(kbps float64) string {
	if kbps >= 1024 {
		return fmt.Sprintf("%.1fM", kbps/1024)
	}
	if kbps < 0 {
		return "0K"
	}
	return fmt.Sprintf("%dK", int(math.Round(kbps)))
}

func maskPassword(pass string) string {
	if pass == "" {
		return ""
	}
	return strings.Repeat("*", len([]rune(pass)))
}

func clipToWidth(s string, maxW int) string {
	if textWidth(s) <= maxW {
		return s
	}
	runes := []rune(s)
	for len(runes) > 0 && textWidth(string(runes)) > maxW {
		runes = runes[1:]
	}
	return string(runes)
}

func isRoomChar(r rune) bool {
	return (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_'
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func easeOutCubic(t float64) float64 {
	u := 1 - clamp01(t)
	return 1 - u*u*u
}

func approach(cur, target, maxDelta float64) float64 {
	if cur < target {
		if cur+maxDelta > target {
			return target
		}
		return cur + maxDelta
	}
	if cur-maxDelta < target {
		return target
	}
	return cur - maxDelta
}
