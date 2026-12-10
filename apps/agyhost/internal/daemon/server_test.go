package daemon

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/A-L-L-A-H/mw-agyhost/internal/config"
)

func TestKillSwitchPersistenceFailureLeavesStateUnchanged(t *testing.T) {
	tmpDir := t.TempDir()
	cfg := config.Default()
	s := NewServer(cfg, tmpDir)

	req, err := s.RequestApproval("update.apply")
	if err != nil {
		t.Fatalf("RequestApproval failed: %v", err)
	}
	if req.Status != "pending" {
		t.Fatalf("expected pending approval, got %q", req.Status)
	}

	persistErr := errors.New("persist denied")
	s.persistKillState = func(bool) error { return persistErr }
	loadCalled := false
	s.loadKillState = func() (bool, bool) {
		loadCalled = true
		t.Fatal("load must not run after persistence failure")
		return false, false
	}

	if err := s.SetKillSwitch(true); !errors.Is(err, persistErr) {
		t.Fatalf("SetKillSwitch error = %v, want %v", err, persistErr)
	}
	if loadCalled {
		t.Fatal("load called after failed persistence")
	}
	if s.KillSwitch() {
		t.Fatal("kill switch changed despite persistence failure")
	}
	if s.cfg.Safety.KillSwitch {
		t.Fatal("config kill switch changed despite persistence failure")
	}
	if s.approvals.IsKillSwitchActive() {
		t.Fatal("approval manager changed despite persistence failure")
	}
	for _, item := range s.approvals.List() {
		if item.ID == req.ID && item.Status == "pending" {
			return
		}
	}
	t.Fatalf("pending approval %s was mutated", req.ID)
}

func TestKillSwitchReloadFailureLeavesStateUnchanged(t *testing.T) {
	tmpDir := t.TempDir()
	cfg := config.Default()
	s := NewServer(cfg, tmpDir)

	req, err := s.RequestApproval("update.apply")
	if err != nil {
		t.Fatalf("RequestApproval failed: %v", err)
	}
	s.persistKillState = func(active bool) error { return s.persistKillSwitchState(active) }
	s.loadKillState = func() (bool, bool) { return false, false }

	if err := s.SetKillSwitch(true); err == nil {
		t.Fatal("SetKillSwitch must fail when persisted state cannot be reloaded")
	}
	if s.KillSwitch() {
		t.Fatal("kill switch changed after reload failure")
	}
	if s.cfg.Safety.KillSwitch {
		t.Fatal("config kill switch changed after reload failure")
	}
	if s.approvals.IsKillSwitchActive() {
		t.Fatal("approval manager changed after reload failure")
	}
	for _, item := range s.approvals.List() {
		if item.ID == req.ID && item.Status == "pending" {
			return
		}
	}
	t.Fatalf("pending approval %s was mutated after reload failure", req.ID)
}

func TestKillSwitchReloadMismatchLeavesStateUnchanged(t *testing.T) {
	tmpDir := t.TempDir()
	cfg := config.Default()
	s := NewServer(cfg, tmpDir)

	req, err := s.RequestApproval("update.apply")
	if err != nil {
		t.Fatalf("RequestApproval failed: %v", err)
	}
	s.persistKillState = func(active bool) error { return s.persistKillSwitchState(active) }
	s.loadKillState = func() (bool, bool) { return false, true }

	if err := s.SetKillSwitch(true); err == nil {
		t.Fatal("SetKillSwitch must fail on persisted-state mismatch")
	}
	if s.KillSwitch() {
		t.Fatal("kill switch changed after reload mismatch")
	}
	if s.cfg.Safety.KillSwitch {
		t.Fatal("config kill switch changed after reload mismatch")
	}
	if s.approvals.IsKillSwitchActive() {
		t.Fatal("approval manager changed after reload mismatch")
	}
	for _, item := range s.approvals.List() {
		if item.ID == req.ID && item.Status == "pending" {
			return
		}
	}
	t.Fatalf("pending approval %s was mutated after reload mismatch", req.ID)
}
func TestKillSwitchSetReloadsPersistedState(t *testing.T) {
	tmpDir := t.TempDir()
	cfg := config.Default()
	s := NewServer(cfg, tmpDir)
	persistCalls := 0
	s.persistKillState = func(active bool) error {
		persistCalls++
		return s.persistKillSwitchState(active)
	}
	s.loadKillState = func() (bool, bool) { return true, true }

	if err := s.SetKillSwitch(true); err != nil {
		t.Fatalf("SetKillSwitch failed: %v", err)
	}
	if persistCalls != 1 {
		t.Fatalf("persist calls = %d, want 1", persistCalls)
	}
	if !s.KillSwitch() {
		t.Fatal("kill switch must follow persisted state")
	}
	if !s.cfg.Safety.KillSwitch {
		t.Fatal("config must follow persisted state")
	}
	if !s.approvals.IsKillSwitchActive() {
		t.Fatal("approvals must follow persisted state")
	}
	data, err := os.ReadFile(filepath.Join(tmpDir, "state", killSwitchFileName))
	if err != nil {
		t.Fatal(err)
	}
	var persisted struct {
		Active bool `json:"active"`
	}
	if err := json.Unmarshal(data, &persisted); err != nil {
		t.Fatal(err)
	}
	if !persisted.Active {
		t.Fatal("persisted state should be active")
	}
}

func TestKillSwitchWritePersists(t *testing.T) {
	tmpDir := t.TempDir()

	cfg := config.Default()
	s := NewServer(cfg, tmpDir)

	// Set kill switch to true
	if err := s.SetKillSwitch(true); err != nil {
		t.Fatalf("SetKillSwitch failed: %v", err)
	}

	if !s.KillSwitch() {
		t.Fatal("kill switch should be active")
	}

	// Verify file was persisted
	stateDir := filepath.Join(tmpDir, "state")
	killSwitchPath := filepath.Join(stateDir, "kill-switch.json")

	data, err := os.ReadFile(killSwitchPath)
	if err != nil {
		t.Fatalf("failed to read kill switch file: %v", err)
	}

	var persisted struct {
		Active bool `json:"active"`
	}
	if err := json.Unmarshal(data, &persisted); err != nil {
		t.Fatalf("failed to unmarshal kill switch: %v", err)
	}

	if !persisted.Active {
		t.Fatal("persisted kill switch should be true")
	}
}

func TestKillSwitchLoadRestoresState(t *testing.T) {
	// Create a persisted kill switch file
	tmpDir := t.TempDir()
	stateDir := filepath.Join(tmpDir, "state")
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatal(err)
	}

	killSwitchPath := filepath.Join(stateDir, "kill-switch.json")
	data, _ := json.MarshalIndent(map[string]bool{"active": true}, "", "  ")
	if err := os.WriteFile(killSwitchPath, data, 0o600); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	s := NewServer(cfg, tmpDir)

	// Kill switch should be loaded from disk
	if !s.KillSwitch() {
		t.Fatal("kill switch should be loaded from disk and active")
	}

	if !s.cfg.Safety.KillSwitch {
		t.Fatal("config safety kill switch should reflect loaded state")
	}
}

func TestKillSwitchCancelsPendingApprovals(t *testing.T) {
	tmpDir := t.TempDir()

	cfg := config.Default()
	s := NewServer(cfg, tmpDir)

	// Request an approval
	req, err := s.RequestApproval("update.apply")
	if err != nil {
		t.Fatalf("RequestApproval failed: %v", err)
	}

	if req.Status != "pending" {
		t.Fatalf("expected pending status, got %s", req.Status)
	}

	// Activate kill switch
	if err := s.SetKillSwitch(true); err != nil {
		t.Fatalf("SetKillSwitch failed: %v", err)
	}

	// New approval requests should be blocked
	_, err = s.RequestApproval("update.apply")
	if err == nil {
		t.Fatal("approval request should be blocked when kill switch is active")
	}

	// Approving existing request should be blocked
	err = s.ApproveRequest(req.ID, "YES", false)
	if err == nil {
		t.Fatal("approval should be blocked when kill switch is active")
	}
}

func TestKillSwitchRepeatSafeStartup(t *testing.T) {
	tmpDir := t.TempDir()

	cfg := config.Default()
	cfg.Safety.KillSwitch = true

	// First server creation
	s1 := NewServer(cfg, tmpDir)
	if !s1.KillSwitch() {
		t.Fatal("first server should have kill switch active")
	}

	// Second server creation (simulating restart)
	s2 := NewServer(cfg, tmpDir)
	if !s2.KillSwitch() {
		t.Fatal("second server should load kill switch from disk")
	}

	// Third server creation
	s3 := NewServer(cfg, tmpDir)
	if !s3.KillSwitch() {
		t.Fatal("third server should load kill switch from disk")
	}
}

func TestKillSwitchRepeatSafeShutdown(t *testing.T) {
	tmpDir := t.TempDir()

	cfg := config.Default()
	s := NewServer(cfg, tmpDir)

	// Set kill switch
	if err := s.SetKillSwitch(true); err != nil {
		t.Fatal(err)
	}

	// Multiple stops should be safe
	if err := s.Stop(); err != nil {
		t.Fatalf("first stop failed: %v", err)
	}
	if err := s.Stop(); err != nil {
		t.Fatalf("second stop failed: %v", err)
	}
	if err := s.Stop(); err != nil {
		t.Fatalf("third stop failed: %v", err)
	}

	// Kill switch should still be persisted
	data, err := os.ReadFile(filepath.Join(tmpDir, "state", "kill-switch.json"))
	if err != nil {
		t.Fatal(err)
	}

	var persisted struct {
		Active bool `json:"active"`
	}
	if err := json.Unmarshal(data, &persisted); err != nil {
		t.Fatal(err)
	}
	if !persisted.Active {
		t.Fatal("kill switch should remain persisted after multiple stops")
	}
}

func TestKillSwitchFileFormatCompatibility(t *testing.T) {
	tmpDir := t.TempDir()

	formats := []string{
		`true`,
		`{"active":true}`,
		`{"kill_switch":true}`,
		`{"enabled":true}`,
		`{"active":true,"kill_switch":true,"enabled":true}`,
	}

	for i, format := range formats {
		t.Run("format"+string(rune(i)), func(t *testing.T) {
			stateDir := filepath.Join(tmpDir, "state")
			if err := os.MkdirAll(stateDir, 0o700); err != nil {
				t.Fatal(err)
			}

			killSwitchPath := filepath.Join(stateDir, "kill-switch.json")
			if err := os.WriteFile(killSwitchPath, []byte(format), 0o600); err != nil {
				t.Fatal(err)
			}

			cfg := config.Default()
			s := NewServer(cfg, tmpDir)

			if !s.KillSwitch() {
				t.Fatalf("failed to load kill switch from format: %s", format)
			}

			// Clean up for next iteration
			os.RemoveAll(stateDir)
		})
	}
}

func TestKillSwitchAtomicWrite(t *testing.T) {
	tmpDir := t.TempDir()

	cfg := config.Default()
	s := NewServer(cfg, tmpDir)

	// Rapidly toggle kill switch
	for i := 0; i < 10; i++ {
		active := i%2 == 0
		if err := s.SetKillSwitch(active); err != nil {
			t.Fatalf("SetKillSwitch(%v) failed: %v", active, err)
		}
		if s.KillSwitch() != active {
			t.Fatalf("kill switch state mismatch after toggle %d", i)
		}
	}

	// Final state should be persisted correctly
	data, err := os.ReadFile(filepath.Join(tmpDir, "state", "kill-switch.json"))
	if err != nil {
		t.Fatal(err)
	}

	var persisted struct {
		Active bool `json:"active"`
	}
	if err := json.Unmarshal(data, &persisted); err != nil {
		t.Fatal(err)
	}

	// After 10 toggles (0-9), final should be false (9 is odd)
	if persisted.Active {
		t.Fatal("final persisted state should be false after 10 toggles")
	}
}

func TestKillSwitchLoadWithMissingFile(t *testing.T) {
	tmpDir := t.TempDir()

	cfg := config.Default()
	s := NewServer(cfg, tmpDir)

	// Default should be false when no file exists
	if s.KillSwitch() {
		t.Fatal("kill switch should be false by default")
	}
}

func TestKillSwitchLoadFromLegacyPaths(t *testing.T) {
	// Test legacy path (dataDir/kill-switch.json)
	tmpDir := t.TempDir()
	legacyPath := filepath.Join(tmpDir, "kill-switch.json")
	data, _ := json.Marshal(true)
	if err := os.WriteFile(legacyPath, data, 0o600); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	s := NewServer(cfg, tmpDir)

	if !s.KillSwitch() {
		t.Fatal("should load kill switch from legacy path")
	}
}
