package accessibility_test

import (
	"strings"
	"testing"

	"github.com/A-L-L-A-H/mw-agyhost/internal/tray"
)

// TestTrayBadgeHasTextStatus proves badge status is not conveyed by colour
// alone — every badge exposes a human-readable text label.
func TestTrayBadgeHasTextStatus(t *testing.T) {
	badges := []tray.Badge{
		tray.Healthy(),
		tray.ApprovalPending(3),
		tray.Degraded(),
		tray.KillSwitch(),
		tray.Busy(),
	}
	for _, b := range badges {
		if strings.TrimSpace(b.Label) == "" {
			t.Fatalf("badge %q has no text label", b.Status)
		}
		if strings.TrimSpace(string(b.Status)) == "" {
			t.Fatalf("badge has no status text")
		}
	}
}

// TestTrayBadgeApprovalPendingCount proves the pending count is exposed.
func TestTrayBadgeApprovalPendingCount(t *testing.T) {
	b := tray.ApprovalPending(4)
	if b.PendingCount() != 4 {
		t.Fatalf("expected pending count 4, got %d", b.PendingCount())
	}
	if tray.Healthy().PendingCount() != 0 {
		t.Fatal("healthy badge should report zero pending items")
	}
}

// TestTrayMenuItemsHaveAccessibleNames proves every menu item is labelled.
func TestTrayMenuItemsHaveAccessibleNames(t *testing.T) {
	menu := tray.NewMenu()
	items := menu.Menu()
	if len(items) == 0 {
		t.Fatal("expected menu items")
	}
	for _, item := range items {
		if strings.TrimSpace(item.Label) == "" {
			t.Fatalf("menu action %q has no accessible label", item.Action)
		}
		if strings.TrimSpace(item.Action) == "" {
			t.Fatal("menu item has no stable action identifier")
		}
	}
}

// TestTrayMenuActionsAreComplete proves the expected action set is present.
func TestTrayMenuActionsAreComplete(t *testing.T) {
	menu := tray.NewMenu()
	actions := menu.Actions()
	expected := []string{
		tray.ActionChat,
		tray.ActionIntegrations,
		tray.ActionApprovals,
		tray.ActionReport,
		tray.ActionSettings,
		tray.ActionDoctor,
		tray.ActionQuit,
	}
	if len(actions) != len(expected) {
		t.Fatalf("expected %d menu actions, got %d: %v", len(expected), len(actions), actions)
	}
	seen := map[string]bool{}
	for _, a := range actions {
		seen[a] = true
	}
	for _, e := range expected {
		if !seen[e] {
			t.Fatalf("missing menu action %q", e)
		}
	}
}

// TestTrayMenuCallbacksAreInvocable proves each action can be activated.
func TestTrayMenuCallbacksAreInvocable(t *testing.T) {
	menu := tray.NewMenu()
	called := 0
	for _, action := range menu.Actions() {
		menu.SetAction(action, func() { called++ })
		fn := menu.Action(action)
		if fn == nil {
			t.Fatalf("action %q has no callback", action)
		}
		fn()
	}
	if called != len(menu.Actions()) {
		t.Fatalf("expected %d callback invocations, got %d", len(menu.Actions()), called)
	}
}

// TestTrayMenuOrderIsStable proves the keyboard/menu order is deterministic.
func TestTrayMenuOrderIsStable(t *testing.T) {
	first := tray.NewMenu().Actions()
	second := tray.NewMenu().Actions()
	if len(first) != len(second) {
		t.Fatal("menu length is not deterministic")
	}
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("menu order differs at %d: %q vs %q", i, first[i], second[i])
		}
	}
}
