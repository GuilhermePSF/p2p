package gui

import (
	"fyne.io/fyne/v2"

	"github.com/GuilhermePSF/p2p/internal/facade"
)

// subscribe starts a background listener on the engine's event stream and
// invokes onState, on the Fyne main-thread queue, for every update — starting
// with the current snapshot (engine.Subscribe pushes it immediately). This is
// the single source of truth the whole UI renders from, so the GUI can never
// show stale or conflicting state: there's one process, one subscription.
// Returns an unsubscribe func and a done channel that closes when the goroutine exits.
func subscribe(engine facade.Engine, onState func(*facade.SessionState)) (unsub func(), done <-chan struct{}) {
	ch, unsub := engine.Subscribe()
	stop := make(chan struct{})
	doneCh := make(chan struct{})
	go func() {
		defer close(doneCh)
		for {
			select {
			case ev, ok := <-ch:
				if !ok {
					return
				}
				st := ev.State
				fyne.Do(func() { onState(&st) })
			case <-stop:
				return
			}
		}
	}()
	return func() {
		close(stop)
		unsub()
	}, doneCh
}
