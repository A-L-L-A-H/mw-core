package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/A-L-L-A-H/mw-agyhost/internal/config"
	"github.com/A-L-L-A-H/mw-agyhost/internal/daemon"
	"github.com/A-L-L-A-H/mw-agyhost/internal/instance"
)

func TestNewProductionHostBootstrapsMissingKillState(t *testing.T) {
	tmpDir := t.TempDir()

	// No state/kill-switch.json exists yet — fresh profile.
	host, err := newProductionHost(config.Default(), tmpDir)
	if err != nil {
		t.Fatalf("newProductionHost must succeed on a fresh profile: %v", err)
	}
	if host.daemon == nil {
		t.Fatal("production host must retain daemon")
	}

	// The daemon must have persisted the default kill-switch state (fail-closed: off).
	statePath := filepath.Join(tmpDir, "state", "kill-switch.json")
	raw, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("state/kill-switch.json must be created on bootstrap: %v", err)
	}
	var persisted struct {
		Active bool `json:"active"`
	}
	if err := json.Unmarshal(raw, &persisted); err != nil {
		t.Fatalf("state/kill-switch.json must be valid JSON: %v", err)
	}
	if persisted.Active {
		t.Fatal("persisted kill switch must default to false (fail-closed)")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := host.daemon.Start(ctx); err != nil {
		t.Fatalf("daemon Start failed: %v", err)
	}
	t.Cleanup(func() { _ = host.daemon.Stop() })
}

func TestNewProductionHostInjectsDaemonAndApprovals(t *testing.T) {
	tmpDir := t.TempDir()
	stateDir := filepath.Join(tmpDir, "state")
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	state := map[string]bool{"active": false}
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	statePath := filepath.Join(stateDir, "kill-switch.json")
	if err := os.WriteFile(statePath, data, 0o600); err != nil {
		t.Fatal(err)
	}

	host, err := newProductionHost(config.Default(), tmpDir)
	if err != nil {
		t.Fatalf("newProductionHost failed: %v", err)
	}
	if host.daemon == nil {
		t.Fatal("production host must retain daemon")
	}
	if host.web == nil {
		t.Fatal("production host must retain webhost")
	}
	if host.radar == nil || host.daemon.Radar() != host.radar {
		t.Fatal("production host radar must be daemon radar")
	}
	if host.daemon.Approvals() == nil {
		t.Fatal("production host must use daemon approvals")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := host.daemon.Start(ctx); err != nil {
		t.Fatalf("daemon Start failed: %v", err)
	}
	t.Cleanup(func() { _ = host.daemon.Stop() })
	if err := host.web.Start(ctx); err != nil {
		t.Fatalf("webhost Start failed: %v", err)
	}
	t.Cleanup(func() { _ = host.web.Stop() })

	if err := host.daemon.SetKillSwitch(true); err != nil {
		t.Fatalf("SetKillSwitch failed: %v", err)
	}
	if !host.daemon.KillSwitch() {
		t.Fatal("kill switch must be active after mutation")
	}

	raw, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	var persisted struct {
		Active bool `json:"active"`
	}
	if err := json.Unmarshal(raw, &persisted); err != nil {
		t.Fatal(err)
	}
	if !persisted.Active {
		t.Fatal("kill switch mutation must persist to disk")
	}

	reloaded := newDaemonForTest(config.Default(), tmpDir)
	if !reloaded.KillSwitch() {
		t.Fatal("reloaded daemon must observe persisted kill switch")
	}
}

func newDaemonForTest(cfg config.Config, dataDir string) *daemon.Server {
	return daemon.NewServer(cfg, dataDir)
}

// TestRunRefusesSecondInstance proves the production entry point takes the
// single-instance slot: the first call succeeds, a second call is refused with
// the already-running error, and the slot is free again after the release
// function returned by the first call is invoked.
//
// The test is non-vacuous: with the guard removed from run(), the second call
// would succeed and this test would fail.
func TestRunRefusesSecondInstance(t *testing.T) {
	slotName := `Local\A-L-L-A-H.AGYHost.MainTest.` + filepath.Base(t.TempDir())
	release, err := runWithName(slotName)
	if err != nil {
		t.Fatalf("first runWithName() failed: %v", err)
	}
	if release == nil {
		t.Fatal("runWithName() must return a release function")
	}

	if _, err := runWithName(slotName); !errors.Is(err, instance.ErrAlreadyRunning) {
		release()
		t.Fatalf("a second runWithName() must be refused with instance.ErrAlreadyRunning, got %v", err)
	}

	release()

	// After the release the slot must be claimable again, otherwise a
	// legitimate restart of the tray would be permanently blocked.
	release2, err := runWithName(slotName)
	if err != nil {
		t.Fatalf("runWithName() after release must succeed, got %v", err)
	}
	release2()
}
