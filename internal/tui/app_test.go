package tui

import (
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"playp2p/internal/p2p"
)

func TestTUI_MenuNavigation(t *testing.T) {
	app := NewApp()
	if app.currentView != ViewMenu {
		t.Fatalf("expected initial view to be ViewMenu, got %v", app.currentView)
	}

	// [1] DHT Host
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}})
	a := model.(*App)
	if a.currentView != ViewHost || !a.isHost || !a.useDHT {
		t.Fatalf("expected ViewHost with isHost=true, useDHT=true; got view=%v, isHost=%v, useDHT=%v", a.currentView, a.isHost, a.useDHT)
	}

	// Press Esc twice to return to Menu
	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyEsc})
	a = model.(*App)
	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyEsc})
	a = model.(*App)
	if a.currentView != ViewMenu {
		t.Fatalf("expected view ViewMenu after Esc, got %v", a.currentView)
	}

	// [2] DHT Join
	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'2'}})
	a = model.(*App)
	if a.currentView != ViewJoin || a.isHost || !a.useDHT {
		t.Fatalf("expected ViewJoin with isHost=false, useDHT=true; got view=%v, isHost=%v, useDHT=%v", a.currentView, a.isHost, a.useDHT)
	}

	// Return to Menu
	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyEsc})
	a = model.(*App)
	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyEsc})
	a = model.(*App)

	// [3] Manual Host
	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'3'}})
	a = model.(*App)
	if a.currentView != ViewHost || !a.isHost || a.useDHT {
		t.Fatalf("expected ViewHost with isHost=true, useDHT=false; got view=%v, isHost=%v, useDHT=%v", a.currentView, a.isHost, a.useDHT)
	}

	// Return to Menu
	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyEsc})
	a = model.(*App)
	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyEsc})
	a = model.(*App)

	// [4] Manual Join
	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'4'}})
	a = model.(*App)
	if a.currentView != ViewJoin || a.isHost || a.useDHT {
		t.Fatalf("expected ViewJoin with isHost=false, useDHT=false; got view=%v, isHost=%v, useDHT=%v", a.currentView, a.isHost, a.useDHT)
	}
}

func TestTUI_HostOfferCopyInteraction(t *testing.T) {
	app := NewApp()
	app.currentView = ViewHost
	app.isHost = true
	app.useDHT = false
	app.hostStep = HostStepGathering

	testToken := "P2P-OFFER-XYZ123"
	model, _ := app.Update(HostOfferReadyMsg{Token: testToken, Err: nil})
	a := model.(*App)

	if a.hostStep != HostStepOfferReady {
		t.Fatalf("expected HostStepOfferReady, got %v", a.hostStep)
	}
	if a.generatedToken != testToken {
		t.Fatalf("expected generatedToken %q, got %q", testToken, a.generatedToken)
	}
	// Verify copy button is focused and neither text input is focused
	if a.focusIdx != 0 {
		t.Fatalf("expected focusIdx 0 (copy button), got %d", a.focusIdx)
	}
	if a.isInputFocused() {
		t.Fatalf("expected no text input to be focused while on copy button")
	}

	// Pressing 'c' should copy token and NOT write into any field
	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	a = model.(*App)
	if a.answerInput.Value() != "" {
		t.Fatalf("expected answerInput to remain empty, got %q", a.answerInput.Value())
	}

	// Pressing Enter on Copy button should copy and advance focus to answerInput
	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyEnter})
	a = model.(*App)
	if a.focusIdx != 1 {
		t.Fatalf("expected focusIdx 1 after Enter, got %d", a.focusIdx)
	}
	if !a.answerInput.Focused() {
		t.Fatalf("expected answerInput to be focused")
	}

	// While inside answerInput, typing 'c' should type into answerInput
	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	a = model.(*App)
	if a.answerInput.Value() != "c" {
		t.Fatalf("expected answerInput to have 'c', got %q", a.answerInput.Value())
	}

	// ctrl+y should work even while inside answerInput
	model, cmd := a.Update(tea.KeyMsg{Type: tea.KeyCtrlY})
	a = model.(*App)
	if cmd == nil {
		t.Fatalf("expected cmd from ctrl+y")
	}
	if a.toast == "" {
		t.Fatalf("expected toast message from ctrl+y")
	}
}

func TestTUI_DHTHostOfferReadyMsg(t *testing.T) {
	app := NewApp()
	app.currentView = ViewHost
	app.isHost = true
	app.useDHT = true
	app.hostStep = HostStepGathering

	room := "MINE-42"
	model, _ := app.Update(DHTHostOfferReadyMsg{Token: "P2P-OFFER-ABC", Room: room, Err: nil})
	a := model.(*App)

	if a.hostStep != HostStepOfferReady {
		t.Fatalf("expected HostStepOfferReady, got %v", a.hostStep)
	}
	if a.roomCode != room {
		t.Fatalf("expected roomCode %q, got %q", room, a.roomCode)
	}
	if a.focusIdx != 0 {
		t.Fatalf("expected focusIdx 0, got %d", a.focusIdx)
	}
}

func TestTUI_DHTJoinDoneMsg(t *testing.T) {
	app := NewApp()
	app.currentView = ViewJoin
	app.isHost = false
	app.useDHT = true
	app.joinStep = JoinStepGathering

	cp := p2p.NewClientPeer(p2p.ClientConfig{
		LocalPort:  25565,
		OfferToken: "P2P-OFFER-DUMMY",
		Logger:     app.log,
	})

	model, _ := app.Update(DHTJoinDoneMsg{ClientPeer: cp, Room: "MINE-42", Err: nil})
	a := model.(*App)

	if a.currentView != ViewDashboard {
		t.Fatalf("expected ViewDashboard, got %v", a.currentView)
	}
	if a.clientPeer != cp {
		t.Fatalf("expected clientPeer to be set")
	}
	_ = cp.Close()
}

func TestTUI_EscBlurInput(t *testing.T) {
	app := NewApp()
	app.currentView = ViewJoin
	app.useDHT = false
	app.focusIdx = 1
	app.updateFocus()

	if !app.tokenInput.Focused() {
		t.Fatalf("expected tokenInput to be focused")
	}

	// First Esc blurs the input but stays on Join view
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	a := model.(*App)
	if a.tokenInput.Focused() {
		t.Fatalf("expected tokenInput to be blurred after Esc")
	}
	if a.currentView != ViewJoin {
		t.Fatalf("expected view to remain ViewJoin after blur, got %v", a.currentView)
	}

	// Second Esc goes back to Menu
	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyEsc})
	a = model.(*App)
	if a.currentView != ViewMenu {
		t.Fatalf("expected view ViewMenu after second Esc, got %v", a.currentView)
	}
}

func TestTUI_JoinAnswerReadyMsg(t *testing.T) {
	app := NewApp()
	app.currentView = ViewJoin
	app.isHost = false
	app.joinStep = JoinStepGathering

	testToken := "P2P-ANSWER-XYZ456"
	model, _ := app.Update(JoinAnswerReadyMsg{Token: testToken, Err: nil})
	a := model.(*App)

	if a.currentView != ViewDashboard {
		t.Fatalf("expected ViewDashboard, got %v", a.currentView)
	}
	if a.generatedToken != testToken {
		t.Fatalf("expected generatedToken %q, got %q", testToken, a.generatedToken)
	}
}

func TestTUI_RenderSmoke(t *testing.T) {
	app := NewApp()
	app.handleResize(tea.WindowSizeMsg{Width: 100, Height: 30})

	// Menu render
	v := app.View()
	if len(v) == 0 {
		t.Fatalf("empty menu view")
	}

	// DHT Host render: input step
	app.currentView = ViewHost
	app.useDHT = true
	app.hostStep = HostStepInputPort
	v = app.View()
	if len(v) == 0 {
		t.Fatalf("empty dht host input view")
	}

	// DHT Host render: offer ready step
	app.hostStep = HostStepOfferReady
	app.roomCode = "MINE-42"
	v = app.View()
	if len(v) == 0 {
		t.Fatalf("empty dht host offer ready view")
	}

	// Manual Host render: offer ready step
	app.useDHT = false
	app.generatedToken = "P2P-OFFER-DEMO"
	v = app.View()
	if len(v) == 0 {
		t.Fatalf("empty manual host offer ready view")
	}

	// DHT Join render
	app.currentView = ViewJoin
	app.useDHT = true
	app.joinStep = JoinStepInputToken
	v = app.View()
	if len(v) == 0 {
		t.Fatalf("empty dht join view")
	}

	// Manual Join render
	app.useDHT = false
	v = app.View()
	if len(v) == 0 {
		t.Fatalf("empty manual join view")
	}

	// Dashboard render
	app.currentView = ViewDashboard
	app.toast = "Test toast"
	app.toastExpires = time.Now().Add(time.Minute)
	v = app.View()
	if len(v) == 0 {
		t.Fatalf("empty dashboard view")
	}
}
