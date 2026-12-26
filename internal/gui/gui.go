package gui

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"
	_ "image/png"

	"github.com/GuilhermePSF/p2p/internal/facade"
	"github.com/hajimehoshi/ebiten/v2"
)

//go:embed assets/icon_16.png
var icon16PNG []byte

//go:embed assets/icon_32.png
var icon32PNG []byte

//go:embed assets/icon_64.png
var icon64PNG []byte

func loadWindowIcons() ([]image.Image, error) {
	blobs := [][]byte{icon16PNG, icon32PNG, icon64PNG}
	icons := make([]image.Image, 0, len(blobs))
	for _, b := range blobs {
		img, _, err := image.Decode(bytes.NewReader(b))
		if err != nil {
			return nil, fmt.Errorf("decode window icon: %w", err)
		}
		icons = append(icons, img)
	}
	return icons, nil
}

// Run launches the PICO-16 × Switch pixel-art GUI attached to the given Engine.
func Run(engine facade.Engine) error {
	ebiten.SetWindowSize(screenW*scale, screenH*scale)
	ebiten.SetWindowTitle("P2P Tunnel")
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetWindowClosingHandled(true)

	icons, err := loadWindowIcons()
	if err != nil {
		return err
	}
	ebiten.SetWindowIcon(icons)

	app := newGUIApp(engine)
	defer app.close()

	if err := ebiten.RunGame(app); err != nil {
		return fmt.Errorf("run gui: %w", err)
	}
	return nil
}
