package facade

import "sync"

// broadcaster fans out Engine events to active subscribers without blocking or panicking.
// Because publish and unsub serialize on mu, a channel can never be sent to after close.
type broadcaster struct {
	mu   sync.Mutex
	subs map[chan Event]struct{}
}

func newBroadcaster() *broadcaster {
	return &broadcaster{subs: make(map[chan Event]struct{})}
}

func (b *broadcaster) subscribe(initial *Event) (ch <-chan Event, unsub func()) {
	sub := make(chan Event, 64)
	sub <- *initial

	b.mu.Lock()
	b.subs[sub] = struct{}{}
	b.mu.Unlock()

	unsub = func() {
		b.mu.Lock()
		if _, exists := b.subs[sub]; exists {
			delete(b.subs, sub)
			close(sub)
		}
		b.mu.Unlock()
	}
	return sub, unsub
}

func (b *broadcaster) publish(ev *Event) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for ch := range b.subs {
		select {
		case ch <- *ev:
		default:
			// Drop if this subscriber's buffer is saturated so slow UIs never stall the engine.
		}
	}
}
