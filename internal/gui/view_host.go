package gui

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/atotto/clipboard"

	"github.com/GuilhermePSF/p2p/internal/facade"
	"github.com/GuilhermePSF/p2p/internal/logger"
	"github.com/GuilhermePSF/p2p/internal/signaling"
)

// newHostForm builds the "host" panel. On success it just calls engine.Host;
// the status view picks up the resulting state_changed event on its own, so
// this view doesn't need to know what happens next.
func newHostForm(w fyne.Window, engine facade.Engine, winCtx context.Context) fyne.CanvasObject {
	portEntry := widget.NewEntry()
	portEntry.SetText("8080")
	roomEntry := widget.NewEntry()
	roomEntry.SetPlaceHolder("auto-generated if empty")
	passEntry := widget.NewPasswordEntry()

	form := widget.NewForm(
		widget.NewFormItem("Port", portEntry),
		widget.NewFormItem("Room code", roomEntry),
		widget.NewFormItem("Password", passEntry),
	)

	startBtn := widget.NewButton("Start Hosting", func() {
		port, err := strconv.Atoi(strings.TrimSpace(portEntry.Text))
		if err != nil || port <= 0 || port > 65535 {
			dialog.ShowError(fmt.Errorf("invalid port %q: enter a number between 1 and 65535", portEntry.Text), w)
			return
		}
		room := roomEntry.Text
		if room == "" {
			room = signaling.GenerateRandomRoomCode()
		}
		password := passEntry.Text

		go func() {
			st, err := engine.Host(winCtx, facade.HostConfig{
				TargetPort: port,
				RoomCode:   room,
				Password:   password,
			})
			fyne.Do(func() {
				if winCtx.Err() != nil {
					return
				}
				if err != nil {
					dialog.ShowError(err, w)
					return
				}
				clipNote := ""
				if err := clipboard.WriteAll(st.Room); err != nil {
					logger.DefaultLogger.Debug("Clipboard copy failed: %v", err)
				} else {
					clipNote = " (copied to clipboard)"
				}
				msg := fmt.Sprintf("Room code: %s%s\nTunneling port %d. Share the room code with the peer you want to connect.", st.Room, clipNote, st.TargetPort)
				dialog.ShowInformation("Hosting started", msg, w)
			})
		}()
	})

	return container.NewVBox(form, startBtn)
}
