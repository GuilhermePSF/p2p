package gui

import (
	"fyne.io/fyne/v2"

	"playp2p/internal/facade"
)

// subscribe starts a background listener on the engine's event stream and
// invokes onState, on the Fyne main-thread queue, for every update — starting
// with the current snapshot (engine.Subscribe pushes it immediately). This is
// the single source of truth the whole UI renders from, so the GUI can never
// show stale or conflicting state: there's one process, one subscription.
// Returns an unsubscribe func.
func subscribe(engine facade.Engine, onState func(facade.SessionState)) func() {
	ch, unsub := engine.Subscribe()
	go func() {
		for ev := range ch {
			st := ev.State
			fyne.Do(func() { onState(st) })
		}
	}()
	return unsub
}
