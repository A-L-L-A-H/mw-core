package tray

import (
	"strings"
	"testing"
)

func TestTrayDiskWatchdogSummary(t *testing.T) {
	a := New("http://127.0.0.1:8080", nil)
	alerts := a.EvaluateDiskWatchdog()
	if len(alerts) == 0 {
		t.Fatal("expected at least one drive evaluated by tray watchdog")
	}
	summary := a.DiskWatchdogSummary()
	if !strings.HasPrefix(summary, "Disk ") {
		t.Fatalf("unexpected disk watchdog summary: %q", summary)
	}
}
