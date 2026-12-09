package gui

import (
	"context"
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/atotto/clipboard"

	"github.com/GuilhermePSF/p2p/internal/facade"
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
		port := 8080
		fmt.Sscanf(portEntry.Text, "%d", &port)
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
				_ = clipboard.WriteAll(st.Room)
				msg := fmt.Sprintf("Room code: %s (copied to clipboard)\nTunneling port %d. Share the room code with the peer you want to connect.", st.Room, st.TargetPort)
				dialog.ShowInformation("Hosting started", msg, w)
			})
		}()
	})

	return container.NewVBox(form, startBtn)
}
