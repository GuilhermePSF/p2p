package gui

import "image/color"

const (
	screenW = 256
	screenH = 160
	scale   = 3
)

func hx(v uint32) color.RGBA {
	return color.RGBA{
		R: uint8((v >> 16) & 0xff),
		G: uint8((v >> 8) & 0xff),
		B: uint8(v & 0xff),
		A: 255,
	}
}

// PICO-16 inspired palette paired with Nintendo Switch calm neutral UI tones.
var (
	pInk    = hx(0x1E1B26)
	pSlate  = hx(0x525B72)
	pGrey   = hx(0x8A93A6)
	pLightG = hx(0xC5CBD6)
	pBg     = hx(0xECECE8)
	pBgDim  = hx(0xD8D8D1)
	pCard   = hx(0xFAFAFA)
	pWhite  = hx(0xFFFFFF)

	swCyan   = hx(0x00DFC2)
	swCyanLt = hx(0x8CF7E9)
	swCyanDk = hx(0x00A896)
	swBlue   = hx(0x2B7CF6)
	swBlueLt = hx(0x5FA0FA)
	swBlueDk = hx(0x1A52B8)
	swSelBg  = hx(0xC9E0FF)
	swGreen  = hx(0x00C85B)
	swRed    = hx(0xFF2B55)
	swRedDk  = hx(0xB81D40)
	swRedBg  = hx(0xFFE9EE)
	swAmber  = hx(0xFFB81C)

	woodHi = hx(0xD99E5F)
	woodMd = hx(0xB97A3E)
	woodSh = hx(0x965D2C)
	woodDk = hx(0x633B1D)

	legHi = hx(0x8B94A6)
	legMd = hx(0x596275)
	legDk = hx(0x262B38)

	chairHi = hx(0x6A7285)
	chairMd = hx(0x3F4657)
	chairSh = hx(0x252A36)
	chairDk = hx(0x141720)

	monEdge = hx(0x70788A)
	monBody = hx(0x3B4152)
	monDark = hx(0x202430)

	scrOff   = hx(0x6E879E)
	scrOffHi = hx(0xA4C0D6)
	scrOffDk = hx(0x4D6378)

	scrWait   = hx(0x2B7CF6)
	scrWaitHi = hx(0x4E94FA)
	scrWaitDk = hx(0x194EA3)

	scrOn   = hx(0x18C97B)
	scrOnHi = hx(0x3BE095)
	scrOnDk = hx(0x0E824F)

	scrErr   = hx(0xE83256)
	scrErrHi = hx(0xF55E7B)
	scrErrDk = hx(0x9E1935)

	skinLt = hx(0xF6C79C)
	skinMd = hx(0xDFA476)

	hairBlk   = hx(0x201E28)
	hairBlkHi = hx(0x3C384A)
	hairBlkDk = hx(0x111017)

	hairBrn   = hx(0x5E3A28)
	hairBrnHi = hx(0x87583E)
	hairBrnDk = hx(0x3B2317)

	redHi = hx(0xE84B50)
	redMd = hx(0xC22D36)
	redSh = hx(0x8F1B26)
	redDk = hx(0x5E111B)

	bluHi = hx(0x5BA8F5)
	bluMd = hx(0x3279C9)
	bluSh = hx(0x225391)
	bluDk = hx(0x153561)

	pantHi = hx(0x4A5268)
	pantMd = hx(0x2C3245)
	pantDk = hx(0x181B26)

	shoeMd = hx(0x6E4220)
	shoeDk = hx(0x402410)

	paperW  = hx(0xF5F7FA)
	paperSh = hx(0xCBD6E2)
	mugClay = hx(0xD9825B)
	winBg   = hx(0xDBE6F0)
	cableC  = hx(0x41495E)

	bezelLt = hx(0xE2E6EC)
	bezelMd = hx(0xBFC6D2)
	bezelDk = hx(0x8891A3)
	sideHi  = hx(0x4C5468)
	sideMd  = hx(0x323747)
	sideDk  = hx(0x1E222E)
	slotDk  = hx(0x2B3040)
)

// canvas is a fixed 256x160 RGBA pixel buffer uploaded to Ebitengine with nearest-neighbor scaling.
type canvas struct {
	pix [screenW * screenH * 4]byte
}

func (c *canvas) clear(col color.RGBA) {
	for i := 0; i < len(c.pix); i += 4 {
		c.pix[i] = col.R
		c.pix[i+1] = col.G
		c.pix[i+2] = col.B
		c.pix[i+3] = col.A
	}
}

func (c *canvas) set(x, y int, col color.RGBA) {
	if x < 0 || x >= screenW || y < 0 || y >= screenH {
		return
	}
	i := (y*screenW + x) * 4
	c.pix[i] = col.R
	c.pix[i+1] = col.G
	c.pix[i+2] = col.B
	c.pix[i+3] = col.A
}

func (c *canvas) rect(x, y, w, h int, col color.RGBA) {
	for dy := 0; dy < h; dy++ {
		for dx := 0; dx < w; dx++ {
			c.set(x+dx, y+dy, col)
		}
	}
}

func (c *canvas) roundCard(x, y, w, h int, fill, border color.RGBA) {
	c.rect(x+1, y, w-2, h, border)
	c.rect(x, y+1, w, h-2, border)
	c.rect(x+1, y+1, w-2, h-2, fill)
}
