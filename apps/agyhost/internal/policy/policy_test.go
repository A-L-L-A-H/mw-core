package policy

import (
	"testing"
	"time"
)

func TestTiers(t *testing.T) {
	if !IsReadOnly("doctor") {
		t.Fatal("doctor must be read-only")
	}
	if IsReadOnly("shell.exec") {
		t.Fatal("shell.exec must not be read-only")
	}
}

func TestEvaluateKillSwitch(t *testing.T) {
	a, _ := Lookup("doctor")
	if err := Evaluate(a, Approval{Approved: true}, true); err == nil {
		t.Fatal("kill switch must block")
	}
}

func TestEvaluateNeverAutomatable(t *testing.T) {
	a, _ := Lookup("shell.exec")
	if err := Evaluate(a, Approval{Approved: true, Admin: true, TypedConfirm: "CONFIRM", At: time.Now()}, false); err == nil {
		t.Fatal("shell.exec must always be blocked")
	}
}

func TestEvaluateTier3(t *testing.T) {
	a, _ := Lookup("update.apply")
	bad := Approval{Approved: true, Admin: false, TypedConfirm: "CONFIRM", At: time.Now()}
	if err := Evaluate(a, bad, false); err == nil {
		t.Fatal("admin required")
	}
	good := Approval{Approved: true, Admin: true, TypedConfirm: "CONFIRM", At: time.Now()}
	if err := Evaluate(a, good, false); err != nil {
		t.Fatal(err)
	}
	expired := Approval{Approved: true, Admin: true, TypedConfirm: "CONFIRM", At: time.Now().Add(-6 * time.Minute)}
	if err := Evaluate(a, expired, false); err == nil {
		t.Fatal("expired approval must fail")
	}
}
