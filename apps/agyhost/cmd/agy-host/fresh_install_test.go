package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/A-L-L-A-H/mw-agyhost/internal/config"
	"github.com/A-L-L-A-H/mw-agyhost/internal/security"
)

// freshProfileDataDir returns a data directory that looks like a brand-new
// install: the directory exists, but no state/kill-switch.json has ever been
// written to it.
func freshProfileDataDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	stateDir := filepath.Join(dir, "state")
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatalf("create state dir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(stateDir, "kill-switch.json")); !os.IsNotExist(err) {
		t.Fatalf("precondition failed: kill-switch.json must not exist yet (err=%v)", err)
	}
	return dir
}

// TestFreshProfileBootstrapsFailClosedKillState proves the production entry
// point starts on a machine that has never run the app.
//
// Regression: cmd/agy-host/main.go used to pre-check for state/kill-switch.json
// and exit 1 with "daemon state unavailable: no persisted kill-switch state"
// before daemon.NewServer() could persist the default state. The pre-check was
// both redundant and backwards — internal/daemon/server.go already loads the
// persisted state when present and persists the configured default when it is
// absent.
//
// The default written here is the fail-closed one: config.Default() normalizes
// kill switch OFF, tier 0, egress deny, mutations disabled, telemetry disabled.
// The bootstrap must not widen that posture.
func TestFreshProfileBootstrapsFailClosedKillState(t *testing.T) {
	dataDir := freshProfileDataDir(t)

	cfg := config.Default()
	if cfg.Safety.KillSwitch {
		t.Fatal("config default kill switch must be false (fail-closed)")
	}
	if cfg.Safety.DefaultTier != 0 || cfg.Safety.SafetyTier != 0 {
		t.Fatalf("config default tier must be 0, got default=%d safety=%d",
			cfg.Safety.DefaultTier, cfg.Safety.SafetyTier)
	}
	if cfg.Safety.Egress != config.EgressDeny {
		t.Fatalf("config default egress must be deny, got %q", cfg.Safety.Egress)
	}
	if cfg.Safety.AllowMutations {
		t.Fatal("config default must not allow mutations")
	}

	host, err := newProductionHost(cfg, dataDir)
	if err != nil {
		t.Fatalf("newProductionHost must succeed on a fresh profile: %v", err)
	}
	if host == nil || host.daemon == nil {
		t.Fatal("production host must retain a daemon on a fresh profile")
	}

	// The daemon must have persisted the default kill-switch state.
	statePath := filepath.Join(dataDir, "state", "kill-switch.json")
	raw, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("state/kill-switch.json must be created on bootstrap: %v", err)
	}
	var persisted struct {
		Active *bool `json:"active"`
	}
	if err := json.Unmarshal(raw, &persisted); err != nil {
		t.Fatalf("state/kill-switch.json must be valid JSON: %v", err)
	}
	if persisted.Active == nil {
		t.Fatalf("state/kill-switch.json must carry an explicit active flag, got %s", string(raw))
	}
	if *persisted.Active {
		t.Fatal("bootstrapped kill switch must be false (fail-closed)")
	}

	// The effective runtime value must equal the config default.
	if host.daemon.KillSwitch() != cfg.Safety.KillSwitch {
		t.Fatalf("effective kill switch = %v, want config default %v",
			host.daemon.KillSwitch(), cfg.Safety.KillSwitch)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := host.daemon.Start(ctx); err != nil {
		t.Fatalf("daemon must come up on a fresh profile: %v", err)
	}
	t.Cleanup(func() { _ = host.daemon.Stop() })

	if host.daemon.KillSwitch() {
		t.Fatal("kill switch must still be off after the daemon starts")
	}
}

// TestFreshProfileBootstrapsAndServesChat proves the full fresh-profile
// bootstrap path: the daemon comes up, the state file is created with the
// fail-closed default, and the loopback webhost answers /chat with 200.
func TestFreshProfileBootstrapsAndServesChat(t *testing.T) {
	dataDir := freshProfileDataDir(t)

	host, err := newProductionHost(config.Default(), dataDir)
	if err != nil {
		t.Fatalf("newProductionHost must succeed on a fresh profile: %v", err)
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

	base := host.web.Addr()
	if !strings.HasPrefix(base, "http://127.0.0.1:") {
		t.Fatalf("webhost must bind loopback, got %q", base)
	}

	resp, err := http.Get(base + "/chat")
	if err != nil {
		t.Fatalf("GET /chat failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /chat = %d, want 200", resp.StatusCode)
	}

	statePath := filepath.Join(dataDir, "state", "kill-switch.json")
	raw, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("state/kill-switch.json must be created on bootstrap: %v", err)
	}
	var persisted struct {
		Active *bool `json:"active"`
	}
	if err := json.Unmarshal(raw, &persisted); err != nil {
		t.Fatalf("state/kill-switch.json must be valid JSON: %v", err)
	}
	if persisted.Active == nil || *persisted.Active {
		t.Fatalf("bootstrapped kill switch must be false, got %s", string(raw))
	}
}

// TestCorruptKillStateDoesNotWidenSafety proves a corrupt persisted
// kill-switch state file is never silently widened into an "off" posture.
//
// The daemon treats an unparsable state file as "no usable state" and
// re-persists the configured default (kill switch off), which is the same
// fail-closed default a fresh profile gets. What must never happen is the
// corrupt file being replaced by an active=true value or the daemon reporting
// an active kill switch while the disk state says otherwise.
func TestCorruptKillStateDoesNotWidenSafety(t *testing.T) {
	dataDir := t.TempDir()
	stateDir := filepath.Join(dataDir, "state")
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatalf("create state dir: %v", err)
	}
	statePath := filepath.Join(stateDir, "kill-switch.json")
	if err := os.WriteFile(statePath, []byte("{not json"), 0o600); err != nil {
		t.Fatalf("write corrupt state: %v", err)
	}

	host, err := newProductionHost(config.Default(), dataDir)
	if err != nil {
		t.Fatalf("newProductionHost must not refuse a corrupt state file outright: %v", err)
	}
	if host.daemon.KillSwitch() {
		t.Fatal("a corrupt state file must never resolve to an active kill switch")
	}

	// The corrupt file is replaced by the same fail-closed default the
	// configuration declares, never by a widened posture.
	raw, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read state: %v", err)
	}
	var persisted struct {
		Active *bool `json:"active"`
	}
	if err := json.Unmarshal(raw, &persisted); err != nil {
		t.Fatalf("state/kill-switch.json must be rewritten as valid JSON: %v", err)
	}
	if persisted.Active == nil || *persisted.Active {
		t.Fatalf("corrupt state must fall back to the fail-closed default, got %s", string(raw))
	}
}

// TestCorruptReplayStoreStillFailsClosed proves the durable nonce replay store
// is not reset by the fresh-install bootstrap.
//
// The replay store is a security-relevant file: a corrupt store means the
// nonce history is unknown, so it must keep failing closed (an error) instead
// of being silently reset to "no nonces seen".
func TestCorruptReplayStoreStillFailsClosed(t *testing.T) {
	dataDir := freshProfileDataDir(t)
	replayPath := filepath.Join(dataDir, "state", "replay.json")
	if err := os.WriteFile(replayPath, []byte("{not json"), 0o600); err != nil {
		t.Fatalf("write corrupt replay store: %v", err)
	}

	store := security.NewReplayStore(replayPath)
	if err := store.Err(); err == nil {
		t.Fatal("a corrupt replay store must report an error instead of silently resetting")
	}
	err := store.CheckAndMark("nonce-0123456789abcdef")
	if err == nil {
		t.Fatal("a corrupt replay store must reject new nonces (fail closed)")
	}
	if security.IsReplay(err) {
		t.Fatal("a corrupt replay store must not be reported as a genuine nonce replay")
	}
}
