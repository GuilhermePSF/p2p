package gui

import (
	"context"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/GuilhermePSF/p2p/internal/facade"
	"github.com/GuilhermePSF/p2p/internal/logger"
)

// Run builds and shows the p2p native window, driving engine in-process.
// There is no separate daemon: this window IS the session owner, so its
// status panel can never disagree with reality.
func Run(engine facade.Engine) error {
	a := app.New()
	w := a.NewWindow("p2p")
	w.Resize(fyne.NewSize(440, 360))

	// Create a cancellable context for the window; cancel on close.
	winCtx, cancelWin := context.WithCancel(context.Background())

	status := newStatusView()
	action := container.NewVBox()

	var disconnectWg sync.WaitGroup

	showChooser := func() {
		var hostBtn, joinBtn *widget.Button
		hostBtn = widget.NewButton("Host", func() {
			action.Objects = []fyne.CanvasObject{newHostForm(w, engine, winCtx)}
			action.Refresh()
		})
		joinBtn = widget.NewButton("Join", func() {
			action.Objects = []fyne.CanvasObject{newJoinForm(w, engine, winCtx)}
			action.Refresh()
		})
		action.Objects = []fyne.CanvasObject{hostBtn, joinBtn}
		action.Refresh()
	}

	disconnectBtn := widget.NewButton("Disconnect", func() {
		disconnectWg.Add(1)
		go func() {
			defer disconnectWg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := engine.Disconnect(ctx); err != nil {
				logger.DefaultLogger.Warn("Disconnect error: %v", err)
			}
		}()
	})

	unsub, done := subscribe(engine, func(st *facade.SessionState) {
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
		cancelWin()
		unsub()
		// Wait for subscribe goroutine to exit.
		select {
		case <-done:
		case <-time.After(1 * time.Second):
		}
		disconnectWg.Wait()
		if err := engine.Shutdown(); err != nil {
			logger.DefaultLogger.Debug("Shutdown error: %v", err)
		}
	})

	w.ShowAndRun()
	return nil
}
