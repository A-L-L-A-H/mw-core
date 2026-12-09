//go:build !windows

package tray

import "testing"

// TestNonWindowsAPIParity asserts that the non-Windows shell exposes the same
// Menu/Badge API as the Windows shell.
func TestNonWindowsAPIParity(t *testing.T) {
	a := New("http://127.0.0.1:8080", nil)

	if a.Menu() == nil {
		t.Fatal("Menu() returned nil")
	}
	if got := len(a.Menu().Actions()); got != 7 {
		t.Errorf("Menu actions count = %d, want 7", got)
	}

	if !a.Badge().IsHealthy() {
		t.Errorf("default badge = %v, want healthy", a.Badge().Status)
	}

	a.SetBadge(ApprovalPending(2))
	if got := a.Badge().PendingCount(); got != 2 {
		t.Errorf("PendingCount = %d, want 2", got)
	}

	called := false
	a.SetAction(ActionChat, func() { called = true })
	if fn := a.Menu().Action(ActionChat); fn == nil {
		t.Fatal("Action(chat) is nil after SetAction")
	} else {
		fn()
	}
	if !called {
		t.Error("ActionFunc was not invoked")
	}
}
