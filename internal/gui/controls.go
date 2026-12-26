package gui

import (
	"strings"
	"unicode"

	"github.com/GuilhermePSF/p2p/internal/signaling"
	"github.com/atotto/clipboard"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

func isShortcutModPressed() bool {
	return ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta)
}

func isKeyRepeat(k ebiten.Key) bool {
	if inpututil.IsKeyJustPressed(k) {
		return true
	}
	d := inpututil.KeyPressDuration(k)
	return d >= 24 && d%3 == 0
}

func (a *guiApp) handleInput() {
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		a.handleClick(a.hoverX, a.hoverY)
	}
	if a.draggingSel {
		if ebiten.IsFocused() && ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
			a.updateDragSelection(a.hoverX)
		} else {
			a.draggingSel = false
		}
	}

	switch a.phase {
	case phaseIdle, phaseFailed:
		a.handleDrawerKeys()
	case phaseConnecting, phaseConnected:
		if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
			a.disconnectToIdle()
		}
		if isShortcutModPressed() && inpututil.IsKeyJustPressed(ebiten.KeyC) {
			a.copyRoomCode()
		}
	case phaseConfirming:
		// Wait briefly for the Switch-style click beat.
	}
}

func (a *guiApp) handleClick(mx, my int) {
	if rectMuteBtn.contains(mx, my) {
		a.sfx.toggleMute()
		return
	}
	switch a.phase {
	case phaseIdle, phaseFailed:
		a.handleDrawerClick(mx, my)
	case phaseConnecting, phaseConnected:
		a.handleBarClick(mx, my)
	case phaseConfirming:
		// Ignore clicks during the brief connect beat.
	}
}

func (a *guiApp) handleBarClick(mx, my int) {
	switch {
	case rectBarCopy.contains(mx, my):
		a.copyRoomCode()
	case rectBarShare.contains(mx, my):
		a.copyInvite()
	case rectBarClose.contains(mx, my):
		a.disconnectToIdle()
	}
}

func (a *guiApp) handleDrawerClick(mx, my int) {
	if a.drawerT > 0.05 {
		return
	}
	switch {
	case rectTabHost.contains(mx, my):
		if a.joinTab {
			a.joinTab = false
			a.errMsg = ""
			a.draggingSel = false
			if strings.TrimSpace(a.roomText) == "" {
				a.roomText = signaling.GenerateRandomRoomCode()
			}
			a.editor.setCaret(len([]rune(a.focusedText())), len([]rune(a.focusedText())))
			a.sfx.play(sfxClick)
		}
	case rectTabJoin.contains(mx, my):
		if !a.joinTab {
			a.joinTab = true
			a.errMsg = ""
			a.draggingSel = false
			a.sfx.play(sfxClick)
		}
	case rectShareIdle.contains(mx, my):
		a.copyInvite()
	case rectCopyRoom.contains(mx, my):
		a.copyRoomCode()
	case rectEyePass.contains(mx, my):
		a.showPass = !a.showPass
		a.sfx.play(sfxClick)
	case rectInPort.contains(mx, my):
		a.focusFieldAt(fieldPort, rectInPort.x, mx)
	case rectInRoom.contains(mx, my):
		a.focusFieldAt(fieldRoom, rectInRoom.x, mx)
	case rectInPass.contains(mx, my):
		a.focusFieldAt(fieldPass, rectInPass.x, mx)
	case rectCTA.contains(mx, my):
		a.startAction()
	default:
		a.focus = fieldNone
		a.draggingSel = false
	}
}

func (a *guiApp) fieldDisplay(f inputField) string {
	switch f {
	case fieldPort:
		return a.portText
	case fieldRoom:
		return a.roomText
	case fieldPass:
		if a.showPass {
			return a.passText
		}
		return maskPassword(a.passText)
	case fieldNone:
		return ""
	}
	return ""
}

func (a *guiApp) fieldBoxX(f inputField) int {
	switch f {
	case fieldPort:
		return rectInPort.x
	case fieldRoom:
		return rectInRoom.x
	case fieldPass:
		return rectInPass.x
	case fieldNone:
		return 0
	}
	return 0
}

func (a *guiApp) focusFieldAt(f inputField, boxX, mx int) {
	if a.focus != f {
		a.sfx.play(sfxClick)
	}
	isDouble := a.lastClickField == f && a.now-a.lastClickAt < 0.35
	a.lastClickField = f
	a.lastClickAt = a.now
	a.focus = f
	a.caretTimer = 0

	n := len([]rune(a.fieldDisplay(f)))
	if isDouble {
		a.editor.selectAll(n)
		a.draggingSel = false
		return
	}
	a.editor.setCaret(a.hitTestField(f, boxX, mx), n)
	a.draggingSel = true
}

func (a *guiApp) updateDragSelection(mx int) {
	if a.focus == fieldNone {
		a.draggingSel = false
		return
	}
	n := len([]rune(a.fieldDisplay(a.focus)))
	a.editor.moveTo(a.hitTestField(a.focus, a.fieldBoxX(a.focus), mx), n, true)
	a.caretTimer = 0
}

func (a *guiApp) hitTestField(f inputField, boxX, mx int) int {
	runes := []rune(a.fieldDisplay(f))
	start := 0
	if f >= 0 && int(f) < len(a.viewStart) {
		start = min(a.viewStart[f], len(runes))
	}
	return start + hitTestRune(string(runes[start:]), mx-(boxX+4))
}

func (a *guiApp) handleDrawerKeys() {
	if inpututil.IsKeyJustPressed(ebiten.KeyTab) {
		a.cycleFocus(ebiten.IsKeyPressed(ebiten.KeyShift))
		return
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter) {
		a.startAction()
		return
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		a.focus = fieldNone
		a.draggingSel = false
		return
	}
	if a.focus == fieldNone {
		return
	}
	if isShortcutModPressed() {
		a.handleShortcuts()
		return
	}
	a.handleNavAndEditKeys()
	for _, r := range ebiten.AppendInputChars(nil) {
		a.appendToFocused(string(r))
	}
}

func (a *guiApp) handleNavAndEditKeys() {
	cur := a.focusedText()
	n := len([]rune(cur))
	extend := ebiten.IsKeyPressed(ebiten.KeyShift)
	switch {
	case isKeyRepeat(ebiten.KeyArrowLeft):
		a.editor.moveLeft(n, extend)
		a.caretTimer = 0
	case isKeyRepeat(ebiten.KeyArrowRight):
		a.editor.moveRight(n, extend)
		a.caretTimer = 0
	case inpututil.IsKeyJustPressed(ebiten.KeyHome):
		a.editor.moveTo(0, n, extend)
		a.caretTimer = 0
	case inpututil.IsKeyJustPressed(ebiten.KeyEnd):
		a.editor.moveTo(n, n, extend)
		a.caretTimer = 0
	case isKeyRepeat(ebiten.KeyBackspace):
		a.setFocusedText(a.editor.backspace(cur))
		a.caretTimer = 0
	case isKeyRepeat(ebiten.KeyDelete):
		a.setFocusedText(a.editor.deleteForward(cur))
		a.caretTimer = 0
	}
}

func (a *guiApp) handleShortcuts() {
	cur := a.focusedText()
	extend := ebiten.IsKeyPressed(ebiten.KeyShift)
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyA):
		a.editor.selectAll(len([]rune(cur)))
		a.caretTimer = 0
	case isKeyRepeat(ebiten.KeyArrowLeft):
		a.editor.moveWordLeft(cur, extend)
		a.caretTimer = 0
	case isKeyRepeat(ebiten.KeyArrowRight):
		a.editor.moveWordRight(cur, extend)
		a.caretTimer = 0
	case inpututil.IsKeyJustPressed(ebiten.KeyC):
		a.copyFocusedOrRoom()
	case inpututil.IsKeyJustPressed(ebiten.KeyX):
		if !a.editor.hasSelection() {
			return
		}
		a.copyFocusedOrRoom()
		a.setFocusedText(a.editor.deleteSelection(cur))
		a.caretTimer = 0
	case inpututil.IsKeyJustPressed(ebiten.KeyV):
		pasted, err := clipboard.ReadAll()
		if err != nil {
			a.logDebug("GUI clipboard read: %v", err)
			return
		}
		a.appendToFocused(pasted)
	}
}

func (a *guiApp) cycleFocus(reverse bool) {
	a.caretTimer = 0
	a.draggingSel = false
	a.sfx.play(sfxClick)
	if a.focus == fieldNone {
		a.focus = fieldPort
	} else {
		step := 1
		if reverse {
			step = -1
		}
		a.focus = inputField((int(a.focus) + step + 3) % 3)
	}
	a.editor.selectAll(len([]rune(a.focusedText())))
}

func (a *guiApp) focusedText() string {
	switch a.focus {
	case fieldPort:
		return a.portText
	case fieldRoom:
		return a.roomText
	case fieldPass:
		return a.passText
	case fieldNone:
		return ""
	}
	return ""
}

func (a *guiApp) setFocusedText(v string) {
	switch a.focus {
	case fieldPort:
		a.portText = v
	case fieldRoom:
		a.roomText = v
	case fieldPass:
		a.passText = v
	case fieldNone:
		return
	}
}

func (a *guiApp) appendToFocused(raw string) {
	switch a.focus {
	case fieldPort:
		a.portText = a.editor.insertFiltered(a.portText, raw, 5, unicode.IsDigit)
	case fieldRoom:
		a.roomText = a.editor.insertFiltered(a.roomText, strings.ToUpper(raw), 24, isRoomChar)
	case fieldPass:
		a.passText = a.editor.insertFiltered(a.passText, raw, 32, func(r rune) bool { return r >= 32 && r <= 126 })
	case fieldNone:
		return
	}
	a.caretTimer = 0
}
