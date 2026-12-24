package gui

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/GuilhermePSF/p2p/internal/facade"
)

// statusView always renders the engine's current state, live — never blank.
// Fixing exactly this was the point of collapsing daemon+GUI into one process.
type statusView struct {
	root      *fyne.Container
	engine    *widget.Label
	tunnel    *widget.Label
	telemetry *widget.Label
}

func newStatusView() *statusView {
	v := &statusView{
		engine:    widget.NewLabel("Engine: idle"),
		tunnel:    widget.NewLabel("Tunnel: idle"),
		telemetry: widget.NewLabel(""),
	}
	v.root = container.NewVBox(v.engine, v.tunnel, v.telemetry)
	return v
}

func (v *statusView) update(st *facade.SessionState) {
	mode := st.Mode
	if st.Room != "" {
		mode = fmt.Sprintf("%s [%s]", st.Mode, st.Room)
	}
	v.engine.SetText("Engine: " + mode)

	switch {
	case st.Mode == "idle":
		v.tunnel.SetText("Tunnel: idle")
		v.telemetry.SetText("")
	case st.Connected:
		v.tunnel.SetText(fmt.Sprintf("Tunnel: connected  |  port %d", st.TargetPort))
		v.telemetry.SetText(fmt.Sprintf("RTT %d ms  |  Down %.1f KB/s  |  Up %.1f KB/s  |  streams %d",
			st.RTTMs, st.RXRateKBps, st.TXRateKBps, st.Connections))
	default:
		v.tunnel.SetText(fmt.Sprintf("Tunnel: waiting for peer...  |  port %d", st.TargetPort))
		v.telemetry.SetText("")
	}
}
