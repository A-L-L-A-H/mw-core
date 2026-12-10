// Package tray provides platform-neutral badge/status modeling.
package tray

import (
	"reflect"
	"testing"
)

// TestAppActionWiring verifies that the tray shell can wire all 7 standard
// actions with non-nil callbacks.
func TestAppActionWiring(t *testing.T) {
	base := "http://127.0.0.1:8080"
	a := New(base, nil)

	var quit bool
	var opened []string
	trayActions := map[string]func(){
		ActionChat:         func() { opened = append(opened, base+"/chat") },
		ActionIntegrations: func() { opened = append(opened, base+"/integrations") },
		ActionApprovals:    func() { opened = append(opened, base+"/approvals") },
		ActionReport:       func() { opened = append(opened, base+"/report") },
		ActionSettings:     func() { opened = append(opened, base+"/settings") },
		ActionDoctor:       func() { opened = append(opened, base+"/doctor") },
		ActionQuit:         func() { quit = true },
	}
	for _, action := range a.Menu().Actions() {
		if fn := trayActions[action]; fn != nil {
			a.SetAction(action, fn)
		}
	}

	wantOpened := []string{
		base + "/chat", base + "/integrations", base + "/approvals",
		base + "/report", base + "/settings", base + "/doctor",
	}
	for _, action := range a.Menu().Actions() {
		fn := a.Menu().Action(action)
		if fn == nil {
			t.Fatalf("Action(%q) is nil after wiring", action)
		}
		if action != ActionQuit {
			fn()
		}
	}
	if !reflect.DeepEqual(opened, wantOpened) {
		t.Fatalf("opened URLs = %q, want %q", opened, wantOpened)
	}

	quitFn := a.Menu().Action(ActionQuit)
	quitFn()
	if !quit {
		t.Error("quit callback was not invoked")
	}
}
