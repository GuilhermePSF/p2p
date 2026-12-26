package gui

import (
	"fmt"
	"image/color"
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
)

func (a *guiApp) Draw(screen *ebiten.Image) {
	a.fb.clear(pBg)

	muted := a.sfx != nil && a.sfx.muted
	a.fb.drawSpeaker(screenW-16, 8, muted)

	topY := int(math.Round(a.sceneY))
	floorY := topY + 44
	st := a.visualState()

	if a.phase == phaseConnected {
		a.fb.drawCheck(screenW/2, 24, swGreen)
	}

	a.fb.rect(10, floorY, screenW-20, 1, pBgDim)

	dotPhase := int(a.now * 3.0)
	a.fb.drawDeskPlayer(10, topY, false, true, st, dotPhase)
	a.fb.drawDeskPlayer(screenW-10-spriteW, topY, true, false, st, dotPhase)

	led := towerLED(st)
	lx, ly := a.fb.drawHPTower(57, floorY, false, led)
	rx, ry := a.fb.drawHPTower(screenW-57-towerW, floorY, true, led)

	a.fb.textCenter(39, topY+49, "YOU", pSlate)
	a.fb.textCenter(screenW-39, topY+49, "PEER", pSlate)

	a.fb.drawFloorCable(lx+1, ly, rx-1, ry, floorY, a.cableFrac, a.currentPulseFrac(st), st, a.phase == phaseFailed)

	a.drawStageStatus()
	a.drawOverlayPanels()
	a.drawHoverTooltip()

	a.img.WritePixels(a.fb.pix[:])
	op := &ebiten.DrawImageOptions{}
	op.Filter = ebiten.FilterNearest
	screen.DrawImage(a.img, op)
}

func (a *guiApp) visualState() screenState {
	switch a.phase {
	case phaseIdle:
		return scrStateIdle
	case phaseConnecting:
		return scrStateWait
	case phaseConfirming:
		if a.cableFrac < 0.99 {
			return scrStateWait
		}
		return scrStateOK
	case phaseConnected:
		return scrStateOK
	case phaseFailed:
		return scrStateErr
	}
	return scrStateIdle
}

func towerLED(st screenState) color.RGBA {
	switch st {
	case scrStateWait:
		return swBlue
	case scrStateOK:
		return swGreen
	case scrStateErr:
		return swRed
	case scrStateIdle:
		return pGrey
	}
	return pGrey
}

func (a *guiApp) currentPulseFrac(st screenState) float64 {
	if st == scrStateWait {
		return math.Mod(a.pulseTimer/1.1, 1.0)
	}
	if st == scrStateOK {
		m := math.Mod(a.pulseTimer, durPulseCycle+durPulsePause)
		if m > durPulseCycle {
			return 1.2
		}
		return m / durPulseCycle
	}
	return 0
}

func (a *guiApp) drawStageStatus() {
	room := a.currentRoom()
	port := a.activePort
	if port <= 0 {
		port = 25565
	}
	switch a.phase {
	case phaseConnecting, phaseConfirming:
		msg := "WAITING FOR PEER..."
		if a.joinTab {
			msg = "CONNECTING TO PEER..."
		}
		a.fb.textCenter(screenW/2, 89, msg, pSlate)
		a.drawWaitRoomInfo(room, port)
	case phaseConnected:
		a.fb.textCenter(screenW/2, 98, "SUCCESSFULLY CONNECTED.", pInk)
		rtt := "--"
		if a.rttMs >= 0 {
			rtt = fmt.Sprintf("%dMS", a.rttMs)
		}
		a.fb.textCenter(screenW/2, 108, fmt.Sprintf("%s  ·  %s  ·  :%d", room, rtt, port), pSlate)
	case phaseIdle, phaseFailed:
		return
	}
}

func (a *guiApp) drawWaitRoomInfo(room string, port int) {
	const maxInfoW = screenW - 24
	if a.activePass == "" {
		portSuffix := fmt.Sprintf("  ·  :%d", port)
		rLabel := clipToWidth(room, max(20, maxInfoW-textWidth(portSuffix)))
		a.fb.textCenter(screenW/2, 100, rLabel+portSuffix, pInk)
		return
	}
	pw := a.activePass
	if a.joinTab && !a.showPass {
		pw = maskPassword(pw)
	}
	pwLabel := clipToWidth(strings.ToUpper(pw), 56)
	suffix := fmt.Sprintf("  ·  :%d  ·", port)
	roomMax := max(20, maxInfoW-textWidth(suffix)-10-textWidth(pwLabel))
	prefix := clipToWidth(room, roomMax) + suffix
	totalW := textWidth(prefix) + 10 + textWidth(pwLabel)
	sx := screenW/2 - totalW/2
	a.fb.text(sx, 100, prefix, pInk)
	a.fb.drawLockIcon(sx+textWidth(prefix)+3, 99, pSlate)
	a.fb.text(sx+textWidth(prefix)+10, 100, pwLabel, pInk)
}

func (a *guiApp) drawOverlayPanels() {
	switch a.phase {
	case phaseConnected:
		a.drawIconBar(fmt.Sprintf("%s / %s", formatRate(a.rxKBps), formatRate(a.txKBps)))
	case phaseConnecting, phaseConfirming:
		a.drawIconBar("WSS / LAN / DHT")
	case phaseIdle, phaseFailed:
		eased := easeOutCubic(a.drawerT)
		topY := drawerYUp + int(math.Round(float64(drawerYDown-drawerYUp)*eased))
		a.drawDrawer(topY)
	}
}

func (a *guiApp) drawIconBar(centerText string) {
	a.fb.roundCard(10, 124, screenW-20, 26, pCard, pLightG)
	a.drawCopyButton(rectBarCopy, a.copyTimer > 0, false)
	a.drawCopyButton(rectBarShare, a.shareTimer > 0, true)
	a.fb.textCenter(screenW/2+4, 135, centerText, pSlate)

	closeFill := pCard
	if rectBarClose.contains(a.hoverX, a.hoverY) {
		closeFill = swRedBg
	}
	a.fb.roundCard(rectBarClose.x, rectBarClose.y, rectBarClose.w, rectBarClose.h, closeFill, swRed)
	a.fb.drawMiniX(rectBarClose.x+rectBarClose.w/2, rectBarClose.y+rectBarClose.h/2, swRedDk)
}

func (a *guiApp) drawCopyButton(r rect, flashed, isShare bool) {
	hovered := r.contains(a.hoverX, a.hoverY)
	bg, border, iconCol := pBg, pLightG, pSlate
	if flashed {
		border, iconCol = swGreen, swGreen
	} else if hovered {
		bg, border, iconCol = swBlue, swBlueDk, pWhite
	}
	a.fb.roundCard(r.x, r.y, r.w, r.h, bg, border)
	if flashed {
		a.fb.drawMiniCheck(r.x+r.w/2, r.y+r.h/2, iconCol)
		return
	}
	if isShare {
		a.fb.drawShareIcon(r.x+5, r.y+3, iconCol)
		return
	}
	a.fb.drawCopyIcon(r.x+6, r.y+3, iconCol, bg)
}

func (a *guiApp) drawDrawer(topY int) {
	a.fb.rect(12, topY+2, screenW-24, screenH-topY+6, pBgDim)
	a.fb.roundCard(10, topY, screenW-20, screenH-topY+8, pCard, pLightG)
	a.fb.rect(screenW/2-14, topY+4, 28, 2, pLightG)

	if topY > drawerYDown-10 {
		return
	}

	tabY := topY + 11
	a.fb.roundCard(18, tabY, 70, 14, pBg, pLightG)
	if a.joinTab {
		a.fb.roundCard(53, tabY+1, 34, 12, swBlue, swBlueDk)
		a.fb.textCenter(35, tabY+5, "HOST", pSlate)
		a.fb.textCenter(70, tabY+5, "JOIN", pWhite)
	} else {
		a.fb.roundCard(19, tabY+1, 34, 12, swBlue, swBlueDk)
		a.fb.textCenter(36, tabY+5, "HOST", pWhite)
		a.fb.textCenter(70, tabY+5, "JOIN", pSlate)
	}

	if a.errMsg != "" {
		a.fb.roundCard(94, tabY+1, 122, 12, swRedBg, swRed)
		a.fb.textCenter(155, tabY+5, clipToWidth(a.errMsg, 114), swRedDk)
	}
	a.drawCopyButton(rect{rectShareIdle.x, tabY, rectShareIdle.w, rectShareIdle.h}, a.shareTimer > 0, true)

	inY := topY + 36
	a.drawInput(18, inY, 48, "PORT", a.portText, "", fieldPort, false)
	a.drawInput(72, inY, 88, "ROOM CODE", a.roomText, "AUTO", fieldRoom, true)
	passDisplay := a.passText
	if !a.showPass {
		passDisplay = maskPassword(passDisplay)
	}
	a.drawInput(166, inY, 72, "PASSWORD", passDisplay, "NONE", fieldPass, true)

	btnY := topY + 57
	label := "START HOSTING"
	if a.joinTab {
		label = "CONNECT"
	}
	ring := swCyan
	if rectCTA.contains(a.hoverX, a.hoverY) && a.drawerT < 0.05 {
		ring = swCyanLt
	}
	a.fb.roundCard(66, btnY-1, 124, 17, ring, ring)
	a.fb.roundCard(68, btnY+1, 120, 13, pCard, swCyanDk)
	a.fb.textCenter(screenW/2, btnY+5, label, pInk)
}

func (a *guiApp) drawInput(x, y, w int, label, val, placeholder string, field inputField, hasRightIcon bool) {
	a.fb.text(x+1, y-7, label, pSlate)
	border := pLightG
	if a.focus == field {
		border = swBlueLt
	}
	a.fb.roundCard(x, y, w, 13, pBg, border)

	textAreaW := w - 10
	if hasRightIcon {
		textAreaW = w - 24
	}
	raw := val
	col := pInk
	isPlaceholder := false
	if raw == "" && a.focus != field {
		raw = placeholder
		col = pGrey
		isPlaceholder = true
	}

	curIdx := len([]rune(raw))
	if a.focus == field {
		a.editor.clamp(len([]rune(raw)))
		curIdx = a.editor.cursor
	}
	display, startIdx := visibleWindow(raw, curIdx, textAreaW)
	if field >= 0 && int(field) < len(a.viewStart) {
		a.viewStart[field] = startIdx
	}

	if a.focus == field && a.editor.hasSelection() && !isPlaceholder && display != "" {
		selStart, selEnd := a.editor.selRange(len([]rune(raw)))
		visEnd := startIdx + len([]rune(display))
		ds := max(startIdx, selStart) - startIdx
		de := min(visEnd, selEnd) - startIdx
		if de > ds {
			sx := x + 4 + runeOffsetX(display, ds)
			ex := x + 4 + runeOffsetX(display, de)
			a.fb.rect(sx-1, y+2, ex-sx+1, 9, swSelBg)
		}
	}
	a.fb.text(x+4, y+4, display, col)

	if a.focus == field && int(a.caretTimer*2)%2 == 0 {
		relCur := curIdx - startIdx
		cx := x + 4 + runeOffsetX(display, relCur)
		if relCur > 0 {
			cx--
		}
		a.fb.rect(cx, y+3, 1, 7, swBlueDk)
	}

	if hasRightIcon {
		sepX := x + w - 14
		a.fb.rect(sepX, y+2, 1, 9, pLightG)
		a.drawFieldIcon(field, sepX+3, y+3)
	}
}

func (a *guiApp) drawFieldIcon(field inputField, ix, iy int) {
	switch field {
	case fieldRoom:
		if a.copyTimer > 0 {
			a.fb.drawMiniCheck(ix+3, iy+3, swGreen)
			return
		}
		col := pSlate
		if rectCopyRoom.contains(a.hoverX, a.hoverY) {
			col = swBlue
		}
		a.fb.drawCopyIcon(ix+1, iy, col, pBg)
	case fieldPass:
		col := pSlate
		if rectEyePass.contains(a.hoverX, a.hoverY) {
			col = swBlue
		}
		a.fb.drawEyeIcon(ix, iy+1, a.showPass, col, pBg)
	case fieldPort, fieldNone:
		return
	}
}

func (a *guiApp) drawHoverTooltip() {
	if rectMuteBtn.contains(a.hoverX, a.hoverY) {
		lbl := "MUTE"
		if a.sfx != nil && a.sfx.muted {
			lbl = "SOUND"
		}
		a.fb.drawTooltip(screenW-12, 18, lbl)
		return
	}
	switch a.phase {
	case phaseIdle, phaseFailed:
		switch {
		case rectShareIdle.contains(a.hoverX, a.hoverY):
			a.fb.drawTooltip(rectShareIdle.x+rectShareIdle.w/2, rectShareIdle.y-14, "INVITE")
		case rectCopyRoom.contains(a.hoverX, a.hoverY):
			a.fb.drawTooltip(rectCopyRoom.x+rectCopyRoom.w/2, rectCopyRoom.y-14, "COPY")
		case rectEyePass.contains(a.hoverX, a.hoverY):
			lbl := "SHOW"
			if a.showPass {
				lbl = "HIDE"
			}
			a.fb.drawTooltip(rectEyePass.x+rectEyePass.w/2, rectEyePass.y-14, lbl)
		}
	case phaseConnecting, phaseConfirming:
		a.drawBarTooltip("CANCEL")
	case phaseConnected:
		a.drawBarTooltip("BYE")
	}
}

func (a *guiApp) drawBarTooltip(closeLbl string) {
	switch {
	case rectBarCopy.contains(a.hoverX, a.hoverY):
		a.fb.drawTooltip(rectBarCopy.x+rectBarCopy.w/2, rectBarCopy.y-14, "COPY")
	case rectBarShare.contains(a.hoverX, a.hoverY):
		a.fb.drawTooltip(rectBarShare.x+rectBarShare.w/2, rectBarShare.y-14, "INVITE")
	case rectBarClose.contains(a.hoverX, a.hoverY):
		a.fb.drawTooltip(rectBarClose.x+rectBarClose.w/2, rectBarClose.y-14, closeLbl)
	}
}
