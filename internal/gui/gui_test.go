package gui

import (
	"context"
	"errors"
	"image/color"
	"testing"

	"github.com/GuilhermePSF/p2p/internal/facade"
)

func TestParsePort(t *testing.T) {
	p, err := parsePort("")
	if err != nil || p != 25565 {
		t.Fatalf("expected default 25565, got %d, %v", p, err)
	}
	p, err = parsePort(" 8080 ")
	if err != nil || p != 8080 {
		t.Fatalf("expected 8080, got %d, %v", p, err)
	}
	for _, bad := range []string{"0", "65536", "abc", "-1"} {
		if _, err := parsePort(bad); err == nil {
			t.Fatalf("expected error for port %q", bad)
		}
	}
}

func TestShortErrorAndInvite(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{errors.New("room [X] not found on network"), "ROOM NOT FOUND"},
		{errors.New("context canceled"), "CANCELED"},
		{errors.New("invalid room code"), "INVALID ROOM"},
		{errors.New("context deadline exceeded"), "TIMED OUT"},
		{errors.New("boom"), "CONNECTION FAILED"},
	}
	for _, tc := range cases {
		if got := shortError(tc.err); got != tc.want {
			t.Errorf("shortError(%q) = %q, want %q", tc.err, got, tc.want)
		}
	}
	if got := formatInvite("CRAFT-89", ""); got != "Room: CRAFT-89" {
		t.Fatalf("unexpected invite without pw: %q", got)
	}
	if got := formatInvite("CRAFT-89", "cat42"); got != "Room: CRAFT-89 | Password: cat42" {
		t.Fatalf("unexpected invite with pw: %q", got)
	}
	if got := formatInvite("", "cat42"); got != "" {
		t.Fatalf("expected empty invite when room is empty, got %q", got)
	}
}

func TestTextWidthAndHelpers(t *testing.T) {
	if textWidth("") != 0 {
		t.Fatalf("empty width should be 0")
	}
	if textWidth("A") != 4 {
		t.Fatalf("expected width 4 for A, got %d", textWidth("A"))
	}
	if got := formatRate(42.4); got != "42K" {
		t.Fatalf("expected 42K, got %s", got)
	}
	if got := formatRate(2048); got != "2.0M" {
		t.Fatalf("expected 2.0M, got %s", got)
	}
	if got := maskPassword("secret"); got != "******" {
		t.Fatalf("unexpected mask %q", got)
	}
	if got := clipToWidth("ABCDEFGHIJKLMNOP", 20); textWidth(got) > 20 {
		t.Fatalf("clipToWidth exceeded max width: %q (%d)", got, textWidth(got))
	}
}

func TestTextEditorCursorAndSelection(t *testing.T) {
	var ed textEditor
	s := "CRAFT-89"
	ed.selectAll(len([]rune(s)))
	if !ed.hasSelection() || ed.selectedText(s) != s {
		t.Fatalf("expected full selection, got %q", ed.selectedText(s))
	}

	// Left arrow without Shift collapses to start of selection (0)
	ed.moveLeft(len([]rune(s)), false)
	if ed.hasSelection() || ed.cursor != 0 {
		t.Fatalf("expected collapsed cursor at 0, got %+v", ed)
	}
	// Select first 2 chars with Shift+Right
	ed.moveRight(len([]rune(s)), true)
	ed.moveRight(len([]rune(s)), true)
	if ed.selectedText(s) != "CR" {
		t.Fatalf("expected selection CR, got %q", ed.selectedText(s))
	}
	// Replace selection in place
	s = ed.insertFiltered(s, "DR", 24, isRoomChar)
	if s != "DRAFT-89" || ed.cursor != 2 {
		t.Fatalf("expected DRAFT-89 with cursor 2, got %q (cur=%d)", s, ed.cursor)
	}
	// Move right 1, delete forward ('F'), backspace ('A')
	ed.moveRight(len([]rune(s)), false)
	s = ed.deleteForward(s)
	s = ed.backspace(s)
	if s != "DRT-89" || ed.cursor != 2 {
		t.Fatalf("expected DRT-89 with cursor 2, got %q (cur=%d)", s, ed.cursor)
	}
	// Word jump across '-' separator
	ws := "COOL-ROOM-89"
	ed.setCaret(len([]rune(ws)), len([]rune(ws)))
	ed.moveWordLeft(ws, false)
	if ed.cursor != 10 {
		t.Fatalf("expected wordLeft at 10, got %d", ed.cursor)
	}
	ed.moveWordLeft(ws, true)
	if ed.selectedText(ws) != "ROOM-" {
		t.Fatalf("expected Shift+wordLeft selection 'ROOM-', got %q", ed.selectedText(ws))
	}
	ed.moveWordRight(ws, false)
	if ed.hasSelection() || ed.cursor != 10 {
		t.Fatalf("expected wordRight at 10, got %+v", ed)
	}
	// Hit-testing & visible window
	if got := hitTestRune("25565", 0); got != 0 {
		t.Fatalf("expected index 0 at x=0, got %d", got)
	}
	if mid := hitTestRune("25565", runeOffsetX("25565", 2)); mid != 2 {
		t.Fatalf("expected index 2 at offset of index 2, got %d", mid)
	}
	if end := hitTestRune("25565", 999); end != 5 {
		t.Fatalf("expected index 5 past end, got %d", end)
	}
	sliced, start := visibleWindow("ABCDEFGHIJKLMNOPQRST", 10, 30)
	if textWidth(sliced) > 30 || start > 10 || start+len([]rune(sliced)) < 10 {
		t.Fatalf("visibleWindow lost cursor: sliced=%q start=%d", sliced, start)
	}
}

func TestSynthToneSequence(t *testing.T) {
	pcm := synthToneSequence([]toneSpec{
		{freq: 523.25, dur: 0.05, vol: 0.1, decay: 10},
		{freq: 659.25, dur: 0.05, vol: 0.1, decay: 10, delay: 0.03},
	})
	if len(pcm) == 0 || len(pcm)%4 != 0 {
		t.Fatalf("expected non-empty 16-bit stereo PCM, got %d bytes", len(pcm))
	}
	if empty := synthToneSequence(nil); empty != nil {
		t.Fatalf("expected nil for empty tones")
	}
}

func TestSpritesIconsAndCanvasRender(t *testing.T) {
	var c canvas
	c.clear(pBg)
	floorY := 62
	c.rect(10, floorY, screenW-20, 1, pBgDim)
	for _, st := range []screenState{scrStateIdle, scrStateWait, scrStateOK, scrStateErr} {
		c.drawDeskPlayer(10, 18, false, true, st, 1)
		c.drawDeskPlayer(screenW-10-spriteW, 18, true, false, st, 2)
		lx, ly := c.drawHPTower(57, floorY, false, towerLED(st))
		rx, ry := c.drawHPTower(screenW-57-towerW, floorY, true, towerLED(st))
		c.drawFloorCable(lx+1, ly, rx-1, ry, floorY, 0.5, 0.5, st, st == scrStateErr)
	}
	c.drawSpeaker(screenW-16, 8, false)
	c.drawSpeaker(screenW-16, 8, true)
	c.drawCopyIcon(20, 20, pSlate, pBg)
	c.drawShareIcon(32, 20, pSlate)
	c.drawEyeIcon(44, 20, true, pSlate, pBg)
	c.drawEyeIcon(56, 20, false, pSlate, pBg)
	c.drawLockIcon(68, 20, pSlate)
	c.drawMiniCheck(80, 22, swGreen)
	c.drawMiniX(92, 22, swRed)
	c.drawTooltip(100, 12, "INVITE")
	c.drawCheck(screenW/2, 24, swGreen)
	c.textCenter(screenW/2, 100, "CRAFT-89  ·  18MS  ·  :25565", pSlate)
	c.roundCard(10, 80, 236, 70, pCard, pLightG)
	if c.pix[0] != pBg.R {
		t.Fatalf("expected background pixel at (0,0)")
	}
}

func TestAnimationAndEventTransitions(t *testing.T) {
	var app guiApp
	app.phase = phaseConnecting
	app.joinTab = true
	app.roomText = "CRAFT-89"
	app.portText = "25565"

	app.applyEvent(&facade.Event{
		Type:  "connected",
		State: facade.SessionState{Room: "CRAFT-89", TargetPort: 25565, RTTMs: 18, RXRateKBps: 42, TXRateKBps: 12},
	})
	if app.phase != phaseConfirming {
		t.Fatalf("expected phaseConfirming, got %v", app.phase)
	}
	for i := 0; i < 60; i++ {
		app.updateAnimations(1.0 / 60.0)
	}
	if app.phase != phaseConnected {
		t.Fatalf("expected phaseConnected after animation, got %v", app.phase)
	}
	if app.drawerT != 1.0 || app.cableFrac != 1.0 {
		t.Fatalf("expected settled drawerT=1 cableFrac=1, got %v %v", app.drawerT, app.cableFrac)
	}
	if app.visualState() != scrStateOK {
		t.Fatalf("expected scrStateOK")
	}

	app.applyEvent(&facade.Event{Type: "disconnected"})
	if app.phase != phaseFailed || app.errMsg != "CONNECTION LOST" {
		t.Fatalf("expected phaseFailed on join disconnect, got %v %q", app.phase, app.errMsg)
	}
}

func TestInputHandlersAndSelectAll(t *testing.T) {
	var app guiApp
	app.phase = phaseIdle
	app.roomText = "TEST-1"
	app.portText = "25565"
	app.passText = "cat42"

	app.handleDrawerClick(rectTabJoin.x+2, rectTabJoin.y+2)
	if !app.joinTab {
		t.Fatalf("expected joinTab=true")
	}
	app.handleDrawerClick(rectTabHost.x+2, rectTabHost.y+2)
	if app.joinTab {
		t.Fatalf("expected joinTab=false")
	}
	app.handleDrawerClick(rectEyePass.x+2, rectEyePass.y+2)
	if !app.showPass {
		t.Fatalf("expected showPass=true after eye click")
	}
	app.handleDrawerClick(rectInPort.x+2, rectInPort.y+2)
	if app.focus != fieldPort {
		t.Fatalf("expected fieldPort focused")
	}
	// Click in middle of "25565" -> insert digit at cursor
	midX := rectInPort.x + 4 + runeOffsetX("25565", 2)
	app.now = 1.0
	app.handleDrawerClick(midX, rectInPort.y+4)
	if app.editor.cursor != 2 {
		t.Fatalf("expected cursor 2 on middle click, got %d", app.editor.cursor)
	}
	// Select-all replace and delete
	app.editor.selectAll(len([]rune(app.portText)))
	app.appendToFocused("8080")
	if app.portText != "8080" || app.editor.hasSelection() {
		t.Fatalf("expected select-all replace to 8080, got %q (sel=%v)", app.portText, app.editor.hasSelection())
	}
	// Double-click selects all
	app.now = 2.0
	app.focusFieldAt(fieldPort, rectInPort.x, rectInPort.x+6)
	app.now = 2.1
	app.focusFieldAt(fieldPort, rectInPort.x, rectInPort.x+6)
	if !app.editor.hasSelection() || app.editor.selectedText(app.portText) != "8080" {
		t.Fatalf("expected double-click to select all, got %q", app.editor.selectedText(app.portText))
	}
	app.setFocusedText(app.editor.backspace(app.focusedText()))
	if app.portText != "" || app.editor.hasSelection() {
		t.Fatalf("expected select-all delete to clear port, got %q", app.portText)
	}

	app.cycleFocus(false)
	if app.focus != fieldRoom {
		t.Fatalf("expected fieldRoom after tab")
	}
	app.cycleFocus(true)
	if app.focus != fieldPort {
		t.Fatalf("expected fieldPort after shift+tab")
	}
}

func TestEngineCloseAndMuteToggle(t *testing.T) {
	eng := &fakeEngine{ch: make(chan facade.Event, 4)}
	app := newGUIApp(eng)
	app.phase = phaseIdle
	app.portText = "bad"
	app.startAction()
	if app.phase != phaseFailed || app.errMsg != "INVALID PORT" {
		t.Fatalf("expected INVALID PORT failure, got %v %q", app.phase, app.errMsg)
	}
	app.handleClick(rectMuteBtn.x+2, rectMuteBtn.y+2)
	if !app.sfx.muted {
		t.Fatalf("expected muted after speaker click")
	}
	app.close()
	if !eng.shutdownCalled {
		t.Fatalf("expected Shutdown() to be called")
	}
}

type fakeEngine struct {
	ch             chan facade.Event
	status         facade.SessionState
	shutdownCalled bool
}

func (f *fakeEngine) Host(context.Context, facade.HostConfig) (*facade.SessionState, error) {
	return &facade.SessionState{}, nil
}
func (f *fakeEngine) Join(context.Context, facade.JoinConfig) (*facade.SessionState, error) {
	return &facade.SessionState{}, nil
}
func (f *fakeEngine) Disconnect(context.Context) error { return nil }
func (f *fakeEngine) Status() facade.SessionState      { return f.status }
func (f *fakeEngine) Subscribe() (ch <-chan facade.Event, unsub func()) {
	return f.ch, func() {}
}
func (f *fakeEngine) Probe(context.Context, string, string) (active bool, latencyMs int64, err error) {
	return false, 0, nil
}
func (f *fakeEngine) Shutdown() error {
	f.shutdownCalled = true
	return nil
}

func TestColorHelper(t *testing.T) {
	c := hx(0x112233)
	if c != (color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 255}) {
		t.Fatalf("unexpected color: %+v", c)
	}
}

func TestAllPrintableASCIIGlyphsExist(t *testing.T) {
	for r := rune(32); r <= 126; r++ {
		if r >= 'a' && r <= 'z' {
			continue
		}
		if _, ok := pixelFont[r]; !ok {
			t.Errorf("missing glyph in pixelFont for %q (ASCII %d)", r, r)
		}
	}
}

func TestStatusSyncRecoversDroppedEvent(t *testing.T) {
	eng := &fakeEngine{
		ch:     make(chan facade.Event, 1),
		status: facade.SessionState{Room: "SYNC-1", TargetPort: 25565, Connected: true, RTTMs: 12},
	}
	app := newGUIApp(eng)
	defer app.close()
	app.phase = phaseConnecting
	app.syncStatusPeriodically(0.6)
	if app.phase != phaseConfirming || app.rttMs != 12 {
		t.Fatalf("expected status sync to enter phaseConfirming with rtt=12, got phase=%v rtt=%d", app.phase, app.rttMs)
	}
}
