package gui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/GuilhermePSF/p2p/internal/facade"
)

// newJoinForm builds the "join" panel. Like newHostForm, it fires engine.Join
// and lets the status view react to the resulting event stream.
func newJoinForm(w fyne.Window, engine facade.Engine, winCtx context.Context) fyne.CanvasObject {
	roomEntry := widget.NewEntry()
	roomEntry.SetPlaceHolder("e.g. CRAFT-89")
	portEntry := widget.NewEntry()
	portEntry.SetText("8080")
	passEntry := widget.NewPasswordEntry()
	peerEntry := widget.NewEntry()
	peerEntry.SetPlaceHolder("optional, host IP for a faster direct connection")

	form := widget.NewForm(
		widget.NewFormItem("Room code", roomEntry),
		widget.NewFormItem("Local port", portEntry),
		widget.NewFormItem("Password", passEntry),
		widget.NewFormItem("Peer IP", peerEntry),
	)

	joinBtn := widget.NewButton("Join", func() {
		if roomEntry.Text == "" {
			dialog.ShowError(fmt.Errorf("room code is required"), w)
			return
		}
		port, err := strconv.Atoi(strings.TrimSpace(portEntry.Text))
		if err != nil || port <= 0 || port > 65535 {
			dialog.ShowError(fmt.Errorf("invalid port %q: enter a number between 1 and 65535", portEntry.Text), w)
			return
		}

		go func() {
			ctx, cancel := context.WithTimeout(winCtx, 65*time.Second)
			defer cancel()
			st, err := engine.Join(ctx, facade.JoinConfig{
				LocalPort: port,
				RoomCode:  roomEntry.Text,
				Password:  passEntry.Text,
				PeerIP:    peerEntry.Text,
			})
			fyne.Do(func() {
				if winCtx.Err() != nil {
					return
				}
				if err != nil {
					dialog.ShowError(err, w)
					return
				}
				dialog.ShowInformation("Connected",
					fmt.Sprintf("Joined room %s.\nConnect your client to 127.0.0.1:%d", st.Room, st.TargetPort), w)
			})
		}()
	})

	return container.NewVBox(form, joinBtn)
}
