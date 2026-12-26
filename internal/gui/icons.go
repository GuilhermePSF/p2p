package gui

import "image/color"

func (c *canvas) drawSpeaker(x, y int, muted bool) {
	col := pSlate
	if muted {
		col = pGrey
	}
	c.rect(x, y+2, 2, 3, col)
	c.rect(x+2, y+1, 1, 5, col)
	c.rect(x+3, y, 1, 7, col)
	if muted {
		c.set(x+5, y+2, swRed)
		c.set(x+7, y+2, swRed)
		c.set(x+6, y+3, swRed)
		c.set(x+5, y+4, swRed)
		c.set(x+7, y+4, swRed)
		return
	}
	c.rect(x+5, y+2, 1, 3, swBlue)
	c.set(x+7, y+1, swBlueLt)
	c.rect(x+7, y+2, 1, 3, swBlueLt)
	c.set(x+7, y+5, swBlueLt)
}

func (c *canvas) drawCopyIcon(x, y int, col, bg color.RGBA) {
	c.rect(x, y, 4, 5, col)
	c.rect(x+1, y+1, 2, 3, bg)
	c.rect(x+2, y+2, 4, 5, col)
	c.rect(x+3, y+3, 2, 3, bg)
}

func (c *canvas) drawShareIcon(x, y int, col color.RGBA) {
	c.rect(x, y+2, 1, 5, col)
	c.rect(x, y+6, 6, 1, col)
	c.rect(x+5, y+4, 1, 3, col)
	c.rect(x, y+2, 3, 1, col)
	c.rect(x+4, y, 3, 1, col)
	c.rect(x+6, y, 1, 3, col)
	c.set(x+5, y+1, col)
	c.set(x+4, y+2, col)
	c.set(x+3, y+3, col)
}

func (c *canvas) drawEyeIcon(x, y int, open bool, col, bg color.RGBA) {
	c.rect(x+1, y, 5, 1, col)
	c.rect(x+1, y+4, 5, 1, col)
	c.set(x, y+1, col)
	c.set(x, y+2, col)
	c.set(x, y+3, col)
	c.set(x+6, y+1, col)
	c.set(x+6, y+2, col)
	c.set(x+6, y+3, col)
	c.rect(x+2, y+1, 3, 3, col)
	c.set(x+3, y+2, bg)
	if !open {
		c.set(x+1, y+4, col)
		c.set(x+2, y+3, col)
		c.set(x+3, y+2, col)
		c.set(x+4, y+1, col)
		c.set(x+5, y, col)
	}
}

func (c *canvas) drawLockIcon(x, y int, col color.RGBA) {
	c.rect(x+1, y, 3, 1, col)
	c.set(x+1, y+1, col)
	c.set(x+3, y+1, col)
	c.rect(x, y+2, 5, 4, col)
	c.set(x+2, y+3, pBg)
	c.set(x+2, y+4, pBg)
}

func (c *canvas) drawMiniCheck(cx, cy int, col color.RGBA) {
	c.set(cx-2, cy, col)
	c.set(cx-1, cy+1, col)
	c.set(cx, cy, col)
	c.set(cx+1, cy-1, col)
	c.set(cx+2, cy-2, col)
}

func (c *canvas) drawMiniX(cx, cy int, col color.RGBA) {
	for i := -2; i <= 2; i++ {
		c.set(cx+i, cy+i, col)
		c.set(cx+i, cy-i, col)
	}
}

func (c *canvas) drawTooltip(cx, y int, label string) {
	tw := textWidth(label) + 8
	x := cx - tw/2
	if x < 2 {
		x = 2
	} else if x+tw > screenW-2 {
		x = screenW - 2 - tw
	}
	c.roundCard(x, y, tw, 11, pInk, pInk)
	c.textCenter(x+tw/2, y+3, label, pWhite)
	px := max(x+3, min(x+tw-4, cx))
	c.set(px, y+11, pInk)
}
