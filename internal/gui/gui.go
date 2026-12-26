package gui

import (
	"fmt"

	"github.com/GuilhermePSF/p2p/internal/facade"
	"github.com/hajimehoshi/ebiten/v2"
)

// Run launches the PICO-16 × Switch pixel-art GUI attached to the given Engine.
func Run(engine facade.Engine) error {
	ebiten.SetWindowSize(screenW*scale, screenH*scale)
	ebiten.SetWindowTitle("P2P Tunnel")
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetWindowClosingHandled(true)

	app := newGUIApp(engine)
	defer app.close()

	if err := ebiten.RunGame(app); err != nil {
		return fmt.Errorf("run gui: %w", err)
	}
	return nil
}
