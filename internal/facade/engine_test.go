package facade_test

import (
	"context"
	"testing"
	"time"

	"github.com/GuilhermePSF/p2p/internal/facade"
	"github.com/GuilhermePSF/p2p/internal/logger"
)

func TestEngine_InitialState(t *testing.T) {
	eng := facade.NewEngine(logger.DefaultLogger)
	defer eng.Shutdown(false)

	st := eng.Status()
	if st.Mode != "idle" {
		t.Fatalf("expected initial mode 'idle', got '%s'", st.Mode)
	}
	if st.Connected {
		t.Fatalf("expected initially disconnected")
	}
	if st.Hostname == "" {
		t.Fatalf("expected non-empty hostname")
	}
}

func TestEngine_Subscribe(t *testing.T) {
	eng := facade.NewEngine(logger.DefaultLogger)
	defer eng.Shutdown(false)

	ch, unsub := eng.Subscribe()
	defer unsub()

	select {
	case ev := <-ch:
		if ev.Type != "state_changed" {
			t.Fatalf("expected initial event 'state_changed', got '%s'", ev.Type)
		}
		if ev.State.Mode != "idle" {
			t.Fatalf("expected initial event state mode 'idle', got '%s'", ev.State.Mode)
		}
	case <-time.After(1 * time.Second):
		t.Fatalf("timed out waiting for initial subscribe event")
	}
}

func TestEngine_DisconnectIdle(t *testing.T) {
	eng := facade.NewEngine(logger.DefaultLogger)
	defer eng.Shutdown(false)

	if err := eng.Disconnect(context.Background()); err != nil {
		t.Fatalf("expected disconnect on idle to succeed, got %v", err)
	}

	st := eng.Status()
	if st.Mode != "idle" {
		t.Fatalf("expected mode 'idle', got '%s'", st.Mode)
	}
}

func TestEngine_InvalidJoinRoom(t *testing.T) {
	eng := facade.NewEngine(logger.DefaultLogger)
	defer eng.Shutdown(false)

	_, err := eng.Join(context.Background(), facade.JoinConfig{
		LocalPort: 25565,
		RoomCode:  "INVALID ROOM CODE WITH SPACES!",
	})
	if err == nil {
		t.Fatalf("expected error on invalid room code, got nil")
	}
}
