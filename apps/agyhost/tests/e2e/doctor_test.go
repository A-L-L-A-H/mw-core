//go:build e2e_windows

package e2e_test

import (
	"os/exec"
	"testing"
)

func TestDoctorExitZero(t *testing.T) {
	cmd := exec.Command("agy-hostctl", "doctor")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("doctor failed: %v\n%s", err, out)
	}
}
