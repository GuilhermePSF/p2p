package tui

import (
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestTUI_MenuNavigation(t *testing.T) {
	app := NewApp()
	if app.currentView != ViewMenu {
		t.Fatalf("expected initial view to be ViewMenu, got %v", app.currentView)
	}

	// Press 1 to enter Host view
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}})
	a := model.(*App)
	if a.currentView != ViewHost {
		t.Fatalf("expected view ViewHost, got %v", a.currentView)
	}
	if !a.isHost {
		t.Fatalf("expected isHost to be true")
	}

	// Press Esc to return to Menu (when portInput was focused, first Esc blurs, second Esc returns to Menu)
	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyEsc})
	a = model.(*App)
	if a.isInputFocused() {
		t.Fatalf("expected portInput to be blurred after first Esc")
	}

	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyEsc})
	a = model.(*App)
	if a.currentView != ViewMenu {
		t.Fatalf("expected view ViewMenu after second Esc, got %v", a.currentView)
	}

	// Press 2 to enter Join view
	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'2'}})
	a = model.(*App)
	if a.currentView != ViewJoin {
		t.Fatalf("expected view ViewJoin, got %v", a.currentView)
	}
	if a.isHost {
		t.Fatalf("expected isHost to be false")
	}
}

func TestTUI_HostOfferCopyInteraction(t *testing.T) {
	app := NewApp()
	app.currentView = ViewHost
	app.isHost = true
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

	// Pressing Enter or Space on Copy button should copy and advance focus to answerInput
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

func TestTUI_EscBlurInput(t *testing.T) {
	app := NewApp()
	app.currentView = ViewJoin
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

	// Host render
	app.currentView = ViewHost
	v = app.View()
	if len(v) == 0 {
		t.Fatalf("empty host view")
	}

	// Host offer ready render
	app.hostStep = HostStepOfferReady
	app.generatedToken = "P2P-OFFER-DEMO"
	v = app.View()
	if len(v) == 0 {
		t.Fatalf("empty host offer ready view")
	}

	// Join render
	app.currentView = ViewJoin
	v = app.View()
	if len(v) == 0 {
		t.Fatalf("empty join view")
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
