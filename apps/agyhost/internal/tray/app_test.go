// Package tray provides platform-neutral badge/status modeling.
package tray

import "testing"

func TestBadgeStatuses(t *testing.T) {
	tests := []struct {
		name     string
		badge    Badge
		wantStat Status
		wantCnt  int
		wantHlth bool
	}{
		{"healthy", Healthy(), StatusHealthy, 0, true},
		{"approval pending", ApprovalPending(3), StatusApprovalPending, 3, false},
		{"degraded", Degraded(), StatusDegraded, 0, false},
		{"kill switch", KillSwitch(), StatusKillSwitch, 0, false},
		{"busy", Busy(), StatusBusy, 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.badge.Status != tc.wantStat {
				t.Errorf("Status = %q, want %q", tc.badge.Status, tc.wantStat)
			}
			if tc.badge.PendingCount() != tc.wantCnt {
				t.Errorf("PendingCount = %d, want %d", tc.badge.PendingCount(), tc.wantCnt)
			}
			if tc.badge.IsHealthy() != tc.wantHlth {
				t.Errorf("IsHealthy = %v, want %v", tc.badge.IsHealthy(), tc.wantHlth)
			}
		})
	}
}

func TestDefaultLabels(t *testing.T) {
	labels := DefaultLabels()
	want := map[string]string{
		ActionChat:         "Chat",
		ActionIntegrations: "Integrations",
		ActionApprovals:    "Approvals",
		ActionReport:       "Report",
		ActionSettings:     "Settings",
		ActionDoctor:       "Doctor",
		ActionQuit:         "Quit",
	}
	for k, v := range want {
		if labels[k] != v {
			t.Errorf("DefaultLabels[%q] = %q, want %q", k, labels[k], v)
		}
	}
}

func TestMenuActions(t *testing.T) {
	m := NewMenu()
	actions := m.Actions()
	want := []string{
		ActionChat,
		ActionIntegrations,
		ActionApprovals,
		ActionReport,
		ActionSettings,
		ActionDoctor,
		ActionQuit,
	}
	if len(actions) != len(want) {
		t.Fatalf("Actions count = %d, want %d", len(actions), len(want))
	}
	for i, a := range actions {
		if a != want[i] {
			t.Errorf("Actions[%d] = %q, want %q", i, a, want[i])
		}
	}
}

func TestMenuItems(t *testing.T) {
	m := NewMenu()
	items := m.Menu()
	if len(items) != 7 {
		t.Fatalf("Menu items count = %d, want 7", len(items))
	}
	for i, item := range items {
		if item.Action != m.Actions()[i] {
			t.Errorf("Item %d action = %q, want %q", i, item.Action, m.Actions()[i])
		}
		if item.Label == "" {
			t.Errorf("Item %d has empty label", i)
		}
	}
}

func TestMenuSetAction(t *testing.T) {
	m := NewMenu()
	called := false
	m.SetAction(ActionChat, func() { called = true })
	fn := m.Action(ActionChat)
	if fn == nil {
		t.Fatal("Action(chat) returned nil after SetAction")
	}
	fn()
	if !called {
		t.Error("ActionFunc was not called")
	}
}

func TestMenuSetActionUnknown(t *testing.T) {
	m := NewMenu()
	m.SetAction("nonexistent", func() {})
	// Should be a no-op, not panic
}

func TestMenuActionUnknown(t *testing.T) {
	m := NewMenu()
	fn := m.Action("nonexistent")
	if fn != nil {
		t.Error("Action(unknown) should return nil")
	}
}

func TestMenuReturnsCopy(t *testing.T) {
	m := NewMenu()
	items1 := m.Menu()
	items2 := m.Menu()
	// Mutate the first copy
	items1[0].Label = "MUTATED"
	// Second copy should be unaffected
	if items2[0].Label == "MUTATED" {
		t.Error("Menu() should return a copy, not the internal slice")
	}
}
