package gui

import (
	"context"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"playp2p/internal/facade"
)

// Run builds and shows the Play2P native window, driving engine in-process.
// There is no separate daemon: this window IS the session owner, so its
// status panel can never disagree with reality.
func Run(engine facade.Engine) error {
	a := app.New()
	w := a.NewWindow("Play2P")
	w.Resize(fyne.NewSize(440, 360))

	status := newStatusView()
	action := container.NewVBox()

	showChooser := func() {
		var hostBtn, joinBtn *widget.Button
		hostBtn = widget.NewButton("Host", func() {
			action.Objects = []fyne.CanvasObject{newHostForm(w, engine)}
			action.Refresh()
		})
		joinBtn = widget.NewButton("Join", func() {
			action.Objects = []fyne.CanvasObject{newJoinForm(w, engine)}
			action.Refresh()
		})
		action.Objects = []fyne.CanvasObject{hostBtn, joinBtn}
		action.Refresh()
	}

	disconnectBtn := widget.NewButton("Disconnect", func() {
		go func() { _ = engine.Disconnect(context.Background()) }()
	})

	unsub := subscribe(engine, func(st facade.SessionState) {
		status.update(st)
		if st.Mode == "idle" {
			showChooser()
		} else {
			action.Objects = []fyne.CanvasObject{disconnectBtn}
			action.Refresh()
		}
	})

	w.SetContent(container.NewVBox(status.root, widget.NewSeparator(), action))
	w.SetOnClosed(func() {
		unsub()
		_ = engine.Shutdown(false)
	})

	w.ShowAndRun()
	return nil
}
