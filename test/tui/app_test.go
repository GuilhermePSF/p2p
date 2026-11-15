package tui_test

import (
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"playp2p/internal/p2p"
	"playp2p/internal/tui"
)

func TestTUI_MenuNavigation(t *testing.T) {
	app := tui.NewApp()
	if app.CurrentView() != tui.ViewMenu {
		t.Fatalf("expected initial view to be ViewMenu, got %v", app.CurrentView())
	}

	// [1] DHT Host
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}})
	a := model.(*tui.App)
	if a.CurrentView() != tui.ViewHost || !a.IsHost() || !a.UseDHT() {
		t.Fatalf("expected ViewHost with isHost=true, useDHT=true; got view=%v, isHost=%v, useDHT=%v", a.CurrentView(), a.IsHost(), a.UseDHT())
	}

	// Press Esc twice to return to Menu
	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyEsc})
	a = model.(*tui.App)
	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyEsc})
	a = model.(*tui.App)
	if a.CurrentView() != tui.ViewMenu {
		t.Fatalf("expected view ViewMenu after Esc, got %v", a.CurrentView())
	}

	// [2] DHT Join
	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'2'}})
	a = model.(*tui.App)
	if a.CurrentView() != tui.ViewJoin || a.IsHost() || !a.UseDHT() {
		t.Fatalf("expected ViewJoin with isHost=false, useDHT=true; got view=%v, isHost=%v, useDHT=%v", a.CurrentView(), a.IsHost(), a.UseDHT())
	}

	// Return to Menu
	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyEsc})
	a = model.(*tui.App)
	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyEsc})
	a = model.(*tui.App)

	// [3] Manual Host
	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'3'}})
	a = model.(*tui.App)
	if a.CurrentView() != tui.ViewHost || !a.IsHost() || a.UseDHT() {
		t.Fatalf("expected ViewHost with isHost=true, useDHT=false; got view=%v, isHost=%v, useDHT=%v", a.CurrentView(), a.IsHost(), a.UseDHT())
	}

	// Return to Menu
	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyEsc})
	a = model.(*tui.App)
	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyEsc})
	a = model.(*tui.App)

	// [4] Manual Join
	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'4'}})
	a = model.(*tui.App)
	if a.CurrentView() != tui.ViewJoin || a.IsHost() || a.UseDHT() {
		t.Fatalf("expected ViewJoin with isHost=false, useDHT=false; got view=%v, isHost=%v, useDHT=%v", a.CurrentView(), a.IsHost(), a.UseDHT())
	}
}

func TestTUI_HostOfferCopyInteraction(t *testing.T) {
	app := tui.NewApp()
	app.SetCurrentView(tui.ViewHost)
	app.SetIsHost(true)
	app.SetUseDHT(false)
	app.SetHostStep(tui.HostStepGathering)

	testToken := "P2P-OFFER-XYZ123"
	model, _ := app.Update(tui.HostOfferReadyMsg{Token: testToken, Err: nil})
	a := model.(*tui.App)

	if a.HostStep() != tui.HostStepOfferReady {
		t.Fatalf("expected HostStepOfferReady, got %v", a.HostStep())
	}
	if a.GeneratedToken() != testToken {
		t.Fatalf("expected generatedToken %q, got %q", testToken, a.GeneratedToken())
	}
	// Verify copy button is focused and neither text input is focused
	if a.FocusIdx() != 0 {
		t.Fatalf("expected focusIdx 0 (copy button), got %d", a.FocusIdx())
	}
	if a.IsInputFocused() {
		t.Fatalf("expected no text input to be focused while on copy button")
	}

	// Pressing 'c' should copy token and NOT write into any field
	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	a = model.(*tui.App)
	if a.AnswerInput().Value() != "" {
		t.Fatalf("expected answerInput to remain empty, got %q", a.AnswerInput().Value())
	}

	// Pressing Enter on Copy button should copy and advance focus to answerInput
	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyEnter})
	a = model.(*tui.App)
	if a.FocusIdx() != 1 {
		t.Fatalf("expected focusIdx 1 after Enter, got %d", a.FocusIdx())
	}
	if !a.AnswerInput().Focused() {
		t.Fatalf("expected answerInput to be focused")
	}

	// While inside answerInput, typing 'c' should type into answerInput
	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	a = model.(*tui.App)
	if a.AnswerInput().Value() != "c" {
		t.Fatalf("expected answerInput to have 'c', got %q", a.AnswerInput().Value())
	}

	// ctrl+y should work even while inside answerInput
	model, cmd := a.Update(tea.KeyMsg{Type: tea.KeyCtrlY})
	a = model.(*tui.App)
	if cmd == nil {
		t.Fatalf("expected cmd from ctrl+y")
	}
	if a.Toast() == "" {
		t.Fatalf("expected toast message from ctrl+y")
	}
}

func TestTUI_DHTHostOfferReadyMsg(t *testing.T) {
	app := tui.NewApp()
	app.SetCurrentView(tui.ViewHost)
	app.SetIsHost(true)
	app.SetUseDHT(true)
	app.SetHostStep(tui.HostStepGathering)

	room := "MINE-42"
	model, _ := app.Update(tui.DHTHostOfferReadyMsg{Token: "P2P-OFFER-ABC", Room: room, Err: nil})
	a := model.(*tui.App)

	if a.HostStep() != tui.HostStepOfferReady {
		t.Fatalf("expected HostStepOfferReady, got %v", a.HostStep())
	}
	if a.RoomCode() != room {
		t.Fatalf("expected roomCode %q, got %q", room, a.RoomCode())
	}
	if a.FocusIdx() != 0 {
		t.Fatalf("expected focusIdx 0, got %d", a.FocusIdx())
	}
}

func TestTUI_DHTJoinDoneMsg(t *testing.T) {
	app := tui.NewApp()
	app.SetCurrentView(tui.ViewJoin)
	app.SetIsHost(false)
	app.SetUseDHT(true)
	app.SetJoinStep(tui.JoinStepGathering)

	cp := p2p.NewClientPeer(p2p.ClientConfig{
		LocalPort:  25565,
		OfferToken: "P2P-OFFER-DUMMY",
		Logger:     app.Logger(),
	})

	model, _ := app.Update(tui.DHTJoinDoneMsg{ClientPeer: cp, Room: "MINE-42", Err: nil})
	a := model.(*tui.App)

	if a.CurrentView() != tui.ViewDashboard {
		t.Fatalf("expected ViewDashboard, got %v", a.CurrentView())
	}
	if a.ClientPeer() != cp {
		t.Fatalf("expected clientPeer to be set")
	}
	_ = cp.Close()
}

func TestTUI_EscBlurInput(t *testing.T) {
	app := tui.NewApp()
	app.SetCurrentView(tui.ViewJoin)
	app.SetUseDHT(false)
	app.SetFocusIdx(1)
	app.UpdateFocus()

	if !app.TokenInput().Focused() {
		t.Fatalf("expected tokenInput to be focused")
	}

	// First Esc blurs the input but stays on Join view
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	a := model.(*tui.App)
	if a.TokenInput().Focused() {
		t.Fatalf("expected tokenInput to be blurred after Esc")
	}
	if a.CurrentView() != tui.ViewJoin {
		t.Fatalf("expected view to remain ViewJoin after blur, got %v", a.CurrentView())
	}

	// Second Esc goes back to Menu
	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyEsc})
	a = model.(*tui.App)
	if a.CurrentView() != tui.ViewMenu {
		t.Fatalf("expected view ViewMenu after second Esc, got %v", a.CurrentView())
	}
}

func TestTUI_JoinAnswerReadyMsg(t *testing.T) {
	app := tui.NewApp()
	app.SetCurrentView(tui.ViewJoin)
	app.SetIsHost(false)
	app.SetJoinStep(tui.JoinStepGathering)

	testToken := "P2P-ANSWER-XYZ456"
	model, _ := app.Update(tui.JoinAnswerReadyMsg{Token: testToken, Err: nil})
	a := model.(*tui.App)

	if a.CurrentView() != tui.ViewDashboard {
		t.Fatalf("expected ViewDashboard, got %v", a.CurrentView())
	}
	if a.GeneratedToken() != testToken {
		t.Fatalf("expected generatedToken %q, got %q", testToken, a.GeneratedToken())
	}
}

func TestTUI_RenderSmoke(t *testing.T) {
	app := tui.NewApp()
	app.HandleResize(tea.WindowSizeMsg{Width: 100, Height: 30})

	// Menu render
	v := app.View()
	if len(v) == 0 {
		t.Fatalf("empty menu view")
	}

	// DHT Host render: input step
	app.SetCurrentView(tui.ViewHost)
	app.SetUseDHT(true)
	app.SetHostStep(tui.HostStepInputPort)
	v = app.View()
	if len(v) == 0 {
		t.Fatalf("empty dht host input view")
	}

	// DHT Host render: offer ready step
	app.SetHostStep(tui.HostStepOfferReady)
	app.SetRoomCode("MINE-42")
	v = app.View()
	if len(v) == 0 {
		t.Fatalf("empty dht host offer ready view")
	}

	// Manual Host render: offer ready step
	app.SetUseDHT(false)
	app.SetGeneratedToken("P2P-OFFER-DEMO")
	v = app.View()
	if len(v) == 0 {
		t.Fatalf("empty manual host offer ready view")
	}

	// DHT Join render
	app.SetCurrentView(tui.ViewJoin)
	app.SetUseDHT(true)
	app.SetJoinStep(tui.JoinStepInputToken)
	v = app.View()
	if len(v) == 0 {
		t.Fatalf("empty dht join view")
	}

	// Manual Join render
	app.SetUseDHT(false)
	v = app.View()
	if len(v) == 0 {
		t.Fatalf("empty manual join view")
	}

	// Dashboard render
	app.SetCurrentView(tui.ViewDashboard)
	app.SetToast("Test toast", time.Now().Add(time.Minute))
	v = app.View()
	if len(v) == 0 {
		t.Fatalf("empty dashboard view")
	}
}
