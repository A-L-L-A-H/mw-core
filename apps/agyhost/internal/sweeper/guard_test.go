package sweeper

import (
	"strings"
	"testing"
)

func TestCheckPathWithProcsDetectsLiveBlockingProcess(t *testing.T) {
	reports, err := checkPathWithProcs(
		`C:\Users\dev\.gemini\antigravity\worktrees`,
		func() ([]runningProc, error) {
			return []runningProc{
				{Name: "Antigravity", PID: "4242"},
				{Name: "explorer", PID: "100"},
			}, nil
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(reports) != 1 || !reports[0].Blocking || reports[0].PID != "4242" {
		t.Fatalf("unexpected process reports: %+v", reports)
	}
}

func TestCheckPathWithProcsSkipsStoppedProcess(t *testing.T) {
	reports, err := checkPathWithProcs(
		`C:\Users\dev\AppData\Local\Google\Chrome\User Data\Default\Cache`,
		func() ([]runningProc, error) {
			return []runningProc{{Name: "notepad", PID: "777"}}, nil
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(reports) != 0 {
		t.Fatalf("expected zero live matches when chrome is stopped, got %+v", reports)
	}
}

func TestEvaluateConfirmationRequiresOptInForBlockingProcess(t *testing.T) {
	target := `C:\Users\dev\.gemini\antigravity\worktrees`
	reports := []ProcessReport{{Name: "Antigravity", PID: "4242", Path: target, Blocking: true}}

	blocked := EvaluateConfirmation(target, reports, nil)
	if blocked.Allowed || !blocked.RequiresConfirmation {
		t.Fatalf("expected block requiring confirmation, got %+v", blocked)
	}
	if !strings.Contains(blocked.Reason, "Antigravity") {
		t.Fatalf("expected process name in reason, got %q", blocked.Reason)
	}

	wrongToken := EvaluateConfirmation(target, reports, &GuardConfirmation{
		OptInOverride:      true,
		ConfirmedProcesses: []string{"Antigravity"},
		ConfirmationToken:  "",
	})
	if wrongToken.Allowed {
		t.Fatal("empty confirmation token must not override process guard")
	}

	allowed := EvaluateConfirmation(target, reports, &GuardConfirmation{
		OptInOverride:      true,
		ConfirmedProcesses: []string{"Antigravity"},
		ConfirmationToken:  "CONFIRM",
	})
	if !allowed.Allowed || allowed.RequiresConfirmation {
		t.Fatalf("expected opt-in override to allow, got %+v", allowed)
	}
}
