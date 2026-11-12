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

	// Press Esc to return to Menu
	model, _ = a.Update(tea.KeyMsg{Type: tea.KeyEsc})
	a = model.(*App)
	if a.currentView != ViewMenu {
		t.Fatalf("expected view ViewMenu after Esc, got %v", a.currentView)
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

func TestTUI_InputKeepsRunes(t *testing.T) {
	app := NewApp()

	// Enter Join view
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'2'}})
	a := model.(*App)

	// Ensure tokenInput is focused
	a.focusIdx = 1
	a.updateFocus()

	if !a.tokenInput.Focused() {
		t.Fatalf("expected tokenInput to be focused")
	}

	// Simulate typing 'b', 'c', 'q' - they should NOT trigger global shortcuts
	testRunes := "abcq"
	for _, r := range testRunes {
		model, _ = a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		a = model.(*App)
		// Should still be in ViewJoin!
		if a.currentView != ViewJoin {
			t.Fatalf("typed rune %c caused view change to %v!", r, a.currentView)
		}
	}

	if a.tokenInput.Value() != testRunes {
		t.Fatalf("expected tokenInput value %q, got %q", testRunes, a.tokenInput.Value())
	}
}

func TestTUI_HostOfferReadyMsg(t *testing.T) {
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
	if !a.answerInput.Focused() {
		t.Fatalf("expected answerInput to be focused")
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
