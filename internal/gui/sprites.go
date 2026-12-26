package gui

import (
	"image/color"
	"math"
)

const (
	spriteW = 48
	spriteH = 48
	towerW  = 12
	towerH  = 20
)

type sprite struct {
	px  [spriteH][spriteW]color.RGBA
	set [spriteH][spriteW]bool
}

func (s *sprite) put(x, y int, col color.RGBA) {
	if x >= 0 && x < spriteW && y >= 0 && y < spriteH {
		s.px[y][x] = col
		s.set[y][x] = true
	}
}

func (s *sprite) fillRect(x, y, w, h int, col color.RGBA) {
	for dy := 0; dy < h; dy++ {
		for dx := 0; dx < w; dx++ {
			s.put(x+dx, y+dy, col)
		}
	}
}

func (s *sprite) drawLine(x0, y0, x1, y1 int, col color.RGBA) {
	dx, dy := absInt(x1-x0), absInt(y1-y0)
	sx, sy := stepDir(x0, x1), stepDir(y0, y1)
	err := dx - dy
	for {
		s.put(x0, y0, col)
		if x0 == x1 && y0 == y1 {
			break
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x0 += sx
		}
		if e2 < dx {
			err += dx
			y0 += sy
		}
	}
}

func (s *sprite) blit(rows []string, ox, oy int, pal map[byte]color.RGBA) {
	for ry, row := range rows {
		for rx := 0; rx < len(row); rx++ {
			ch := row[rx]
			if ch == '.' || ch == ' ' {
				continue
			}
			if col, ok := pal[ch]; ok {
				s.put(ox+rx, oy+ry, col)
			}
		}
	}
}

func (s *sprite) drawTo(c *canvas, ox, oy, w, h int, flip bool) {
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if !s.set[y][x] {
				continue
			}
			dx := x
			if flip {
				dx = w - 1 - x
			}
			c.set(ox+dx, oy+y, s.px[y][x])
		}
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func stepDir(from, to int) int {
	if from < to {
		return 1
	}
	return -1
}

type screenState int

const (
	scrStateIdle screenState = iota
	scrStateWait
	scrStateOK
	scrStateErr
)

func screenColors(st screenState) (mainCol, hiCol, dkCol color.RGBA) {
	switch st {
	case scrStateWait:
		return scrWait, scrWaitHi, scrWaitDk
	case scrStateOK:
		return scrOn, scrOnHi, scrOnDk
	case scrStateErr:
		return scrErr, scrErrHi, scrErrDk
	case scrStateIdle:
		return scrOff, scrOffHi, scrOffDk
	}
	return scrOff, scrOffHi, scrOffDk
}

func drawDeskAndMonitor(s *sprite, isRed bool, st screenState) {
	// Outer desk legs (behind slab)
	s.fillRect(6, 28, 2, 13, legDk)
	s.fillRect(7, 28, 1, 12, legMd)
	s.fillRect(6, 40, 2, 2, chairDk)
	s.fillRect(40, 28, 2, 13, legDk)
	s.fillRect(41, 28, 1, 12, legMd)
	s.fillRect(40, 40, 2, 2, chairDk)

	// Wooden desk top slab
	for row := 0; row < 8; row++ {
		y := 21 + row
		xl := 6 - (row / 3)
		xr := 41 + (row / 3)
		for x := xl; x <= xr; x++ {
			col := woodMd
			if row <= 1 {
				col = woodHi
			}
			if row == 0 || x == xl || x == xr || (y == 24 && x > 10 && x < 34) || (y == 26 && x > 22 && x < 38) {
				col = woodSh
			}
			s.put(x, y, col)
		}
	}
	s.drawLine(4, 29, 43, 29, woodSh)
	s.drawLine(4, 30, 43, 30, woodDk)

	// Near front legs
	s.fillRect(5, 30, 3, 13, legDk)
	s.fillRect(6, 30, 1, 12, legHi)
	s.fillRect(5, 42, 3, 2, chairDk)
	s.fillRect(40, 30, 3, 13, legDk)
	s.fillRect(41, 30, 1, 12, legHi)
	s.fillRect(40, 42, 3, 2, chairDk)

	if isRed {
		s.blit([]string{".WWWWW.", "WWsWWWW", "WWWWWW."}, 34, 25, map[byte]color.RGBA{'W': paperW, 's': paperSh})
	} else {
		s.blit([]string{".WW.", "WccW", "WccW", ".WW."}, 35, 23, map[byte]color.RGBA{'W': paperW, 'c': mugClay})
	}

	// Front-facing flat-screen monitor on right side of desk
	s.fillRect(24, 23, 10, 2, monDark)
	s.fillRect(25, 23, 8, 1, monBody)
	s.fillRect(28, 20, 3, 4, monBody)
	s.fillRect(29, 20, 1, 3, monEdge)

	s.fillRect(19, 8, 19, 13, monDark)
	s.fillRect(19, 8, 18, 12, monBody)
	s.drawLine(19, 8, 36, 8, monEdge)
	s.drawLine(37, 9, 37, 19, monDark)
	s.put(36, 8, monEdge)

	scMain, scHi, scDk := screenColors(st)
	s.fillRect(21, 10, 15, 8, scMain)
	s.drawLine(23, 15, 27, 11, scHi)
	s.drawLine(26, 16, 29, 13, scHi)
	s.drawLine(21, 17, 35, 17, scDk)

	switch st {
	case scrStateOK:
		s.put(35, 19, swGreen)
	case scrStateErr:
		s.put(35, 19, swRed)
	case scrStateWait:
		s.put(35, 19, swBlue)
	case scrStateIdle:
		s.fillRect(22, 11, 2, 1, scHi)
		s.fillRect(22, 13, 2, 1, scHi)
		s.fillRect(22, 15, 2, 1, scHi)
		s.fillRect(26, 11, 8, 5, winBg)
	}

	// Keyboard
	s.drawLine(19, 25, 29, 25, monBody)
	s.drawLine(20, 24, 28, 24, monEdge)
}

func drawPersonBackAndChair(s *sprite, isRed bool) {
	shirtHi, shirtMd, shirtSh, shirtDk := redHi, redMd, redSh, redDk
	hMain, hHi, hDk := hairBlk, hairBlkHi, hairBlkDk
	headBack := []string{
		"..DDDDDDD..", ".DhhHHHHHD.", "DHhHHHHHHHD", "DHHhhhhHHHD",
		"DHHHHHHHHHD", "DHHHHHHHHHD", "sHHHHHHHHHs", "SDHHHHHHHDS",
		".DDHHHHHDD.", "..DDSSSDD..",
	}
	if !isRed {
		shirtHi, shirtMd, shirtSh, shirtDk = bluHi, bluMd, bluSh, bluDk
		hMain, hHi, hDk = hairBrn, hairBrnHi, hairBrnDk
		headBack = []string{
			".DDDDDDDD..", "DHhHHHHHHD.", "DHhHHHHHHHD", "DHHHhhhHHHD",
			"DHHHHHHHHHD", "DHHHHHHHHHD", "sHHHHHHHHHs", "SDHHHHHHHDS",
			".DDHHhHHDD.", "..DDSSSDD..",
		}
	}

	// Reaching right arm toward keyboard
	s.blit([]string{".HHMM.", "HHMMss", ".DDssS"}, 21, 20, map[byte]color.RGBA{
		'H': shirtHi, 'M': shirtMd, 'D': shirtDk, 's': skinLt, 'S': skinMd,
	})

	// Hoodie back & shoulders
	s.blit([]string{
		"..DDDHHHMDDD..", ".DHHHHHHHHMMD.", "DHHHHHHHHHHMMD", "DHHHHHHHHHMMMM",
		"DHHHHHHHMMMMMM", "DHHHHHHMMMMMMM", "DHHHHHMMMMMMMM", "DHHHHMMMMMMMMM",
		".DHHMMMMMMMMS.", ".DDMMMMMMMMSS.", "..DDMMMMMMSSD.", "..DDDMMMMSSDD.",
	}, 9, 17, map[byte]color.RGBA{'H': shirtHi, 'M': shirtMd, 'S': shirtSh, 'D': shirtDk})
	s.drawLine(12, 17, 19, 17, shirtSh)
	s.drawLine(13, 18, 18, 18, shirtDk)
	s.drawLine(13, 19, 18, 19, shirtMd)

	// Back of head & hair
	s.blit(headBack, 10, 7, map[byte]color.RGBA{'D': hDk, 'H': hMain, 'h': hHi, 's': skinLt, 'S': skinMd})

	// Seated legs & shoes
	s.fillRect(10, 32, 4, 8, pantMd)
	s.fillRect(10, 32, 1, 8, pantHi)
	s.fillRect(18, 32, 4, 8, pantMd)
	s.fillRect(21, 32, 1, 8, pantDk)
	s.fillRect(9, 40, 4, 2, shoeMd)
	s.fillRect(10, 41, 3, 1, shoeDk)
	s.fillRect(19, 40, 4, 2, shoeMd)
	s.fillRect(19, 41, 3, 1, shoeDk)

	// Ergonomic swivel chair back closest to camera
	s.blit([]string{
		"..HHHHHHHHH..", ".HHMMMMMMMHH.", "HHMMMMMMMMMMD", "HMMMMMMMMMMMD",
		"HMMMMMMMMMMMD", "HMMMMMMMMMMMD", "HMMMMMMMMMMMD", "HMMMMMSMMMMMD",
		"HMMMMMSMMMMMD", ".HMMMMMMMMMD.", "..DDDDDDDDD..",
	}, 9, 23, map[byte]color.RGBA{'H': chairHi, 'M': chairMd, 'S': chairSh, 'D': chairDk})
	s.fillRect(11, 34, 9, 2, chairDk)
	s.fillRect(14, 36, 3, 6, chairDk)
	s.fillRect(15, 36, 1, 5, chairHi)
	s.drawLine(14, 39, 8, 42, chairSh)
	s.fillRect(7, 42, 2, 2, chairDk)
	s.fillRect(14, 41, 3, 3, chairDk)
	s.put(15, 41, chairHi)
	s.drawLine(17, 39, 23, 42, chairSh)
	s.fillRect(22, 42, 2, 2, chairDk)
}

func drawMonitorGlyph(c *canvas, ox, oy int, flip bool, st screenState, dotPhase int) {
	gx := ox + 26
	if flip {
		gx = ox + 16
	}
	switch st {
	case scrStateIdle:
		return
	case scrStateWait:
		for i := 0; i < 3; i++ {
			col := scrWaitHi
			if i == dotPhase%3 {
				col = pWhite
			}
			c.set(gx+i*2, oy+14, col)
		}
	case scrStateOK:
		c.set(gx, oy+14, pWhite)
		c.set(gx+1, oy+15, pWhite)
		c.set(gx+2, oy+14, pWhite)
		c.set(gx+3, oy+13, pWhite)
		c.set(gx+4, oy+12, pWhite)
		c.set(gx+5, oy+11, pWhite)
	case scrStateErr:
		c.set(gx, oy+12, pWhite)
		c.set(gx+4, oy+12, pWhite)
		c.set(gx+1, oy+13, pWhite)
		c.set(gx+3, oy+13, pWhite)
		c.set(gx+2, oy+14, pWhite)
		c.set(gx+1, oy+15, pWhite)
		c.set(gx+3, oy+15, pWhite)
		c.set(gx, oy+16, pWhite)
		c.set(gx+4, oy+16, pWhite)
	}
}

func (c *canvas) drawDeskPlayer(ox, oy int, flip, isRed bool, st screenState, dotPhase int) {
	var s sprite
	c.rect(ox+4, oy+44, 39, 2, pBgDim)
	c.rect(ox+10, oy+45, 27, 2, pBgDim)
	drawDeskAndMonitor(&s, isRed, st)
	drawPersonBackAndChair(&s, isRed)
	s.drawTo(c, ox, oy, spriteW, spriteH, flip)
	drawMonitorGlyph(c, ox, oy, flip, st, dotPhase)
}

func (c *canvas) drawHPTower(x, floorY int, flip bool, led color.RGBA) (portX, portY int) {
	oy := floorY - towerH
	var s sprite

	c.rect(x-1, floorY, towerW+2, 2, pBgDim)

	s.fillRect(1, 0, 10, 1, sideHi)
	s.fillRect(0, 1, 11, 1, sideMd)

	// Matte steel side panel
	s.fillRect(6, 2, 5, 17, sideMd)
	s.fillRect(6, 2, 1, 17, sideHi)
	s.fillRect(10, 2, 1, 17, sideDk)
	for vy := 11; vy <= 15; vy += 2 {
		s.drawLine(8, vy, 9, vy, sideDk)
	}
	s.fillRect(11, 15, 1, 2, sideDk)

	// Vintage HP silver front bezel
	s.fillRect(0, 2, 6, 17, bezelMd)
	s.fillRect(0, 2, 1, 17, bezelLt)
	s.fillRect(5, 2, 1, 17, bezelDk)
	s.fillRect(1, 2, 4, 1, bezelLt)
	s.fillRect(1, 4, 4, 2, slotDk)
	s.put(4, 6, bezelDk)
	s.drawLine(1, 7, 4, 7, bezelDk)
	s.put(2, 10, bezelLt)
	s.put(3, 10, led)
	s.put(2, 12, swBlueDk)
	s.fillRect(1, 14, 4, 1, slotDk)
	s.drawLine(1, 16, 4, 16, bezelDk)
	s.drawLine(1, 17, 4, 17, sideDk)

	// Rubber feet
	s.fillRect(1, 19, 2, 1, sideDk)
	s.fillRect(8, 19, 2, 1, sideDk)

	s.drawTo(c, x, oy, towerW, towerH, flip)
	if flip {
		return x, oy + 16
	}
	return x + towerW - 1, oy + 16
}

func cablePathY(x, x0, y0, x1, y1, gy int) int {
	if x < x0+4 {
		return y0 + (gy-y0)*(x-x0)/4
	}
	if x > x1-4 {
		return y1 + (gy-y1)*(x1-x)/4
	}
	return gy
}

func (c *canvas) drawCordSpan(x0, y0, x1, y1, gy, sx, ex int, col color.RGBA) {
	if sx > ex {
		return
	}
	prevY := cablePathY(sx, x0, y0, x1, y1, gy)
	for x := sx; x <= ex; x++ {
		cy := cablePathY(x, x0, y0, x1, y1, gy)
		c.set(x, cy, col)
		if cy > prevY+1 {
			for yy := prevY + 1; yy < cy; yy++ {
				c.set(x-1, yy, col)
			}
		} else if cy < prevY-1 {
			for yy := cy + 1; yy < prevY; yy++ {
				c.set(x-1, yy, col)
			}
		}
		prevY = cy
	}
}

func (c *canvas) drawMiniPlug(px, py int, facingRight bool, tip color.RGBA) {
	if facingRight {
		c.rect(px, py-1, 2, 3, cableC)
		c.set(px+2, py, tip)
		return
	}
	c.rect(px-1, py-1, 2, 3, cableC)
	c.set(px-2, py, tip)
}

func (c *canvas) drawFloorPulse(x0, x1, gy int, pulseFrac float64) {
	px := x0 + 6 + int(math.Round(float64(x1-x0-12)*pulseFrac))
	for dx := -14; dx <= 4; dx++ {
		xx := px + dx
		if xx < x0+4 || xx > x1-4 {
			continue
		}
		switch {
		case dx >= -3 && dx <= 2:
			c.set(xx, gy-1, swCyanLt)
			c.set(xx, gy, pWhite)
			c.set(xx, gy+1, swCyanLt)
		case dx >= -8:
			c.set(xx, gy, swCyan)
		default:
			c.set(xx, gy, swCyanLt)
		}
	}
	if px >= x0+4 && px <= x1-5 {
		c.set(px+1, gy, swGreen)
		c.set(px, gy, swGreen)
	}
}

func (c *canvas) drawFloorDots(sx, ex, gy int) {
	for x := sx; x <= ex; x += 5 {
		c.set(x, gy, pLightG)
	}
}

func (c *canvas) drawFloorCable(x0, y0, x1, y1, floorY int, cableFrac, pulseFrac float64, st screenState, showCross bool) {
	gy := floorY - 1
	mid := x0 + (x1-x0)/2

	switch st {
	case scrStateIdle:
		c.drawCordSpan(x0, y0, x1, y1, gy, x0, x0+6, cableC)
		c.drawMiniPlug(x0+7, gy, true, pGrey)
		c.drawCordSpan(x0, y0, x1, y1, gy, x1-6, x1, cableC)
		c.drawMiniPlug(x1-7, gy, false, pGrey)
		c.drawFloorDots(x0+14, x1-14, gy)

	case scrStateWait:
		reach := min(x0+6+int(math.Round(float64(x1-x0-12)*cableFrac)), x1-3)
		c.drawCordSpan(x0, y0, x1, y1, gy, x0, reach, cableC)
		tipCol := swAmber
		if cableFrac >= 0.99 {
			tipCol = swCyan
		}
		c.drawMiniPlug(reach+1, gy, true, tipCol)
		if reach > x0+10 {
			beadX := x0 + 6 + int(math.Round(float64(reach-x0-8)*pulseFrac))
			c.rect(beadX-2, gy-1, 5, 3, swBlue)
			c.set(beadX, gy, pWhite)
		}
		if reach+9 < x1-14 {
			c.drawFloorDots(reach+9, x1-14, gy)
		}
		if cableFrac < 0.98 {
			c.drawCordSpan(x0, y0, x1, y1, gy, x1-6, x1, cableC)
			c.drawMiniPlug(x1-7, gy, false, pGrey)
		}

	case scrStateOK:
		c.drawCordSpan(x0, y0, x1, y1, gy, x0, x1, swCyanDk)
		c.drawFloorPulse(x0, x1, gy, pulseFrac)

	case scrStateErr:
		c.drawCordSpan(x0, y0, x1, y1, gy, x0, x0+6, cableC)
		c.drawMiniPlug(x0+7, gy, true, swRed)
		c.drawCordSpan(x0, y0, x1, y1, gy, x1-6, x1, cableC)
		c.drawMiniPlug(x1-7, gy, false, swRed)
		c.drawFloorDots(x0+14, mid-10, gy)
		c.drawFloorDots(mid+10, x1-14, gy)
		if showCross {
			c.drawCross(mid, gy-2, swRed)
		}
	}
}

func (c *canvas) drawCheck(cx, cy int, col color.RGBA) {
	pts := [][2]int{{-4, 0}, {-3, 1}, {-2, 2}, {-1, 3}, {0, 2}, {1, 1}, {2, 0}, {3, -1}, {4, -2}}
	for _, p := range pts {
		c.rect(cx+p[0], cy+p[1], 2, 2, col)
	}
}

func (c *canvas) drawCross(cx, cy int, col color.RGBA) {
	for i := -3; i <= 3; i++ {
		c.rect(cx+i-1, cy+i-1, 2, 2, col)
		c.rect(cx+i-1, cy-i-1, 2, 2, col)
	}
}
