package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/A-L-L-A-H/mw-agyhost/internal/approvals"
	"github.com/A-L-L-A-H/mw-agyhost/internal/config"
	"github.com/A-L-L-A-H/mw-agyhost/internal/discovery"
	"github.com/A-L-L-A-H/mw-agyhost/internal/notify"
	"github.com/A-L-L-A-H/mw-agyhost/internal/policy"
	dailyreport "github.com/A-L-L-A-H/mw-agyhost/internal/report"
	"github.com/A-L-L-A-H/mw-agyhost/internal/scheduler"
	"github.com/A-L-L-A-H/mw-agyhost/internal/store"
	"github.com/A-L-L-A-H/mw-agyhost/internal/taskos"
)

type Server struct {
	Handler func(Envelope) (Envelope, error)

	radar     *discovery.Radar
	approvals *approvals.Manager
	scheduler *scheduler.Scheduler
	audit     *store.AuditLog
	taskos    *taskos.Client
	dataDir   string
	cfg       config.Config

	// initErr records constructor failures (data dir creation, discovery
	// state load, audit log creation). They are reported by Start so callers
	// fail closed instead of running with silently missing infrastructure.
	initErr error
	// auditErr records the first audit Append failure so a vanished audit
	// trail has a signal instead of being swallowed.
	auditErr error

	killMu           sync.RWMutex
	killSwitch       bool
	persistKillState func(bool) error
	loadKillState    func() (bool, bool)

	startMu  sync.Mutex
	started  bool
	stopOnce sync.Once
	stopErr  error
	auditMu  sync.Mutex
	reportMu sync.Mutex

	notifier notify.Notifier
}

type Envelope = struct {
	Type    string         `json:"type"`
	Payload map[string]any `json:"payload,omitempty"`
}

const killSwitchFileName = "kill-switch.json"

func NewServer(cfg config.Config, dataDir string) *Server {
	if dataDir == "" {
		dataDir = cfg.Host.DataDir
	}
	if dataDir == "" {
		dataDir = "."
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return &Server{cfg: cfg, dataDir: dataDir, initErr: fmt.Errorf("create data directory: %w", err)}
	}

	radar := discovery.NewRadar(dataDir)
	if err := radar.Load(); err != nil {
		return &Server{cfg: cfg, dataDir: dataDir, radar: radar, initErr: fmt.Errorf("load discovery state: %w", err)}
	}
	audit, err := store.NewAuditLog(filepath.Join(dataDir, "audit"))
	if err != nil {
		return &Server{cfg: cfg, dataDir: dataDir, radar: radar, initErr: fmt.Errorf("create audit log: %w", err)}
	}

	s := &Server{
		radar:      radar,
		approvals:  approvals.NewManager(),
		scheduler:  scheduler.New(),
		audit:      audit,
		taskos:     taskos.NewClient("http://127.0.0.1:4550"),
		dataDir:    dataDir,
		cfg:        cfg,
		killSwitch: cfg.Safety.KillSwitch,
	}
	s.loadKillState = s.loadKillSwitch
	s.persistKillState = s.persistKillSwitchState

	if active, ok := s.loadKillState(); ok {
		s.killSwitch = active
		s.cfg.Safety.KillSwitch = active
	} else if err := s.persistKillState(s.cfg.Safety.KillSwitch); err != nil {
		// Persistence errors are returned by SetKillSwitch and are also visible
		// through lifecycle Stop. Keep startup usable with in-memory state.
		s.auditAction("kill-switch.persist", "daemon", map[string]any{"success": false})
	}
	s.approvals.KillSwitch(s.KillSwitch())

	// Toast notifications are opt-in. The persistent config schema has no
	// notification field yet, so the toggle is read from the AGY_HOST_TOASTS
	// environment variable and defaults to DISABLED (fail-closed: no toast is
	// ever raised unless a user explicitly enables it).
	s.notifier = notify.NewNotifier(notify.Config{
		Enabled: toastEnabledFromEnv(),
		AppID:   notify.DefaultAppID,
	})

	return s
}

// toastEnabledFromEnv reports whether toast notifications were explicitly
// enabled through the AGY_HOST_TOASTS environment variable. Anything other
// than an explicit affirmative value keeps toasts disabled.
func toastEnabledFromEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("AGY_HOST_TOASTS"))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

// InitError reports a constructor failure (data directory, discovery state,
// or audit log). Start returns it, so a daemon with missing infrastructure
// never serves traffic.
func (s *Server) InitError() error { return s.initErr }

// AuditError reports the first audit Append failure, if any. A non-nil result
// means part of the audit trail was silently lost and must be surfaced.
func (s *Server) AuditError() error {
	s.auditMu.Lock()
	defer s.auditMu.Unlock()
	return s.auditErr
}

// VerifyAuditChain re-verifies the persisted audit hash chain and returns the
// first verification failure, or nil when the chain is intact.
func (s *Server) VerifyAuditChain() error {
	if s == nil || s.audit == nil {
		return errors.New("audit log unavailable")
	}
	_, err := s.audit.Verify()
	return err
}

func (s *Server) Start(ctx context.Context) error {
	s.startMu.Lock()
	defer s.startMu.Unlock()
	if s.started {
		return nil
	}
	if s.initErr != nil {
		return s.initErr
	}

	s.approvals.KillSwitch(s.KillSwitch())
	s.radar.Start(ctx, s.cfg.Discovery)

	s.started = true
	s.auditAction("daemon.start", "daemon", map[string]any{
		"discovery_enabled": s.cfg.Discovery.Enabled,
		"reporting_enabled": s.cfg.Reporting.Enabled,
		"default_tier":      s.cfg.Safety.DefaultTier,
	})
	return nil
}

func (s *Server) Stop() error {
	s.stopOnce.Do(func() {
		if s.scheduler != nil {
			<-s.scheduler.Stop().Done()
		}
		if s.radar != nil {
			if err := s.radar.Save(); err != nil {
				s.stopErr = err
			}
			s.radar.Stop()
		}
		persist := s.persistKillState
		if persist == nil {
			persist = s.persistKillSwitchState
		}
		if err := persist(s.KillSwitch()); err != nil && s.stopErr == nil {
			s.stopErr = err
		}
		s.auditAction("daemon.stop", "daemon", nil)
	})
	return s.stopErr
}

func (s *Server) Radar() *discovery.Radar { return s.radar }

func (s *Server) Approvals() *approvals.Manager { return s.approvals }

func (s *Server) Scheduler() *scheduler.Scheduler { return s.scheduler }

func (s *Server) DataDir() string { return s.dataDir }

func (s *Server) GetDataDir() string { return s.DataDir() }

func (s *Server) AuditLog() *store.AuditLog { return s.audit }

func (s *Server) KillSwitch() bool {
	s.killMu.RLock()
	defer s.killMu.RUnlock()
	return s.killSwitch
}

func (s *Server) IsKillSwitchActive() bool { return s.KillSwitch() }

func (s *Server) SetKillSwitch(active bool) error {
	s.killMu.Lock()
	defer s.killMu.Unlock()

	persist := s.persistKillState
	if persist == nil {
		persist = s.persistKillSwitchState
	}
	if err := persist(active); err != nil {
		s.auditAction("kill-switch.set", "daemon", map[string]any{"active": active, "persisted": false})
		return err
	}

	load := s.loadKillState
	if load == nil {
		load = s.loadKillSwitch
	}
	reloaded, ok := load()
	if !ok {
		s.auditAction("kill-switch.set", "daemon", map[string]any{"active": active, "persisted": false, "reload_failed": true})
		return errors.New("kill switch persistence reload failed")
	}
	if reloaded != active {
		s.auditAction("kill-switch.set", "daemon", map[string]any{"active": active, "persisted": false, "reload_mismatch": true})
		return errors.New("kill switch persistence reload mismatch")
	}

	s.killSwitch = active
	s.cfg.Safety.KillSwitch = active
	if s.approvals != nil {
		s.approvals.KillSwitch(active)
	}
	s.auditAction("kill-switch.set", "daemon", map[string]any{"active": active, "persisted": true})
	return nil
}

func (s *Server) ToggleKillSwitch(active bool) error { return s.SetKillSwitch(active) }

func (s *Server) loadKillSwitch() (bool, bool) {
	paths := []string{
		filepath.Join(s.dataDir, "state", killSwitchFileName),
		filepath.Join(s.dataDir, killSwitchFileName),
	}
	for _, path := range paths {
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var active bool
		if err := json.Unmarshal(b, &active); err == nil {
			return active, true
		}
		var state struct {
			Active     *bool `json:"active"`
			KillSwitch *bool `json:"kill_switch"`
			Enabled    *bool `json:"enabled"`
		}
		if err := json.Unmarshal(b, &state); err == nil {
			for _, v := range []*bool{state.Active, state.KillSwitch, state.Enabled} {
				if v != nil {
					return *v, true
				}
			}
		}
	}
	return false, false
}

// persistKillSwitch is used by tests; marked unused in production builds.
func (s *Server) persistKillSwitch() error {
	s.killMu.RLock()
	active := s.killSwitch
	s.killMu.RUnlock()
	return s.persistKillSwitchState(active)
}

func (s *Server) persistKillSwitchState(active bool) error {
	dir := filepath.Join(s.dataDir, "state")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	path := filepath.Join(dir, killSwitchFileName)
	b, err := json.MarshalIndent(map[string]bool{"active": active}, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')

	tmp, err := os.CreateTemp(dir, ".kill-switch-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		if removeErr := os.Remove(path); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			return err
		}
		if err := os.Rename(tmpPath, path); err != nil {
			return err
		}
	}
	cleanup = false
	return nil
}

func (s *Server) GenerateReport(ctxs ...context.Context) (string, string, error) {
	ctx := context.Background()
	if len(ctxs) > 0 && ctxs[0] != nil {
		ctx = ctxs[0]
	}

	s.reportMu.Lock()
	defer s.reportMu.Unlock()

	status := s.taskos.Status(ctx)
	md, html, err := dailyreport.Generate(dailyreport.Input{
		DataDir:    s.dataDir,
		Discovery:  s.radar.GetState(),
		TaskOS:     status,
		KillSwitch: s.KillSwitch(),
	})
	if err != nil {
		s.auditAction("report.generate", "daemon", map[string]any{"success": false})
		return "", "", err
	}
	s.auditAction("report.generate", "daemon", map[string]any{
		"success": true,
		"md":      md,
		"html":    html,
	})
	s.sendToast(ctx, "AGY Host — report ready", "Your daily report has been generated.")
	return md, html, nil
}

func (s *Server) Report(ctxs ...context.Context) (string, string, error) {
	return s.GenerateReport(ctxs...)
}

func (s *Server) GenerateDailyReport(ctx context.Context) (string, string, error) {
	return s.GenerateReport(ctx)
}

func (s *Server) RequestApproval(action string) (*approvals.Request, error) {
	a, err := policy.Lookup(action)
	if err != nil {
		return nil, err
	}
	if s.KillSwitch() && a.Tier >= policy.Tier1NotifyAppState {
		err := errors.New("blocked: kill switch active")
		s.auditAction("approval.request", "daemon", map[string]any{"action": action, "success": false})
		return nil, err
	}
	if a.NeverAutomat {
		err := errors.New("blocked: action is never automatable")
		s.auditAction("approval.request", "daemon", map[string]any{"action": action, "success": false})
		return nil, err
	}
	req, err := s.approvals.Request(action)
	if err != nil {
		return nil, err
	}
	s.auditAction("approval.request", "daemon", map[string]any{
		"action": action,
		"id":     req.ID,
		"tier":   int(req.Tier),
		"status": req.Status,
	})
	// RequestApproval exposes no context parameter (it is a public seam also
	// reached through the IPC/dashboard paths), and the approval alert must
	// still fire when the requesting operation has already been cancelled. The
	// notify backend performs a single Win32 shell call with no network I/O, so
	// an explicit background context is intentional here.
	s.sendToast(context.Background(), "AGY Host — approval pending", "An action needs your approval: "+action)
	return req, nil
}

func (s *Server) Request(action string) (*approvals.Request, error) { return s.RequestApproval(action) }

func (s *Server) ApproveRequest(id, typedConfirm string, admin bool) error {
	if s.KillSwitch() {
		s.auditAction("approval.approve", "daemon", map[string]any{"id": id, "success": false})
		return errors.New("blocked: kill switch active")
	}
	if err := s.approvals.Approve(id, typedConfirm, admin); err != nil {
		s.auditAction("approval.approve", "daemon", map[string]any{"id": id, "success": false})
		return err
	}
	s.auditAction("approval.approve", "daemon", map[string]any{"id": id, "success": true})
	return nil
}

func (s *Server) Approve(id, typedConfirm string, admin bool) error {
	return s.ApproveRequest(id, typedConfirm, admin)
}

func (s *Server) DenyRequest(id string) error {
	if err := s.approvals.Deny(id); err != nil {
		s.auditAction("approval.deny", "daemon", map[string]any{"id": id, "success": false})
		return err
	}
	s.auditAction("approval.deny", "daemon", map[string]any{"id": id, "success": true})
	return nil
}

func (s *Server) Deny(id string) error { return s.DenyRequest(id) }

func (s *Server) auditAction(action, actor string, meta map[string]any) {
	if s == nil || s.audit == nil {
		return
	}
	s.auditMu.Lock()
	defer s.auditMu.Unlock()
	if err := s.audit.Append(action, actor, meta); err != nil && s.auditErr == nil {
		s.auditErr = fmt.Errorf("audit append %q: %w", action, err)
	}
}

func (s *Server) Serve(listener net.Listener) error {
	for {
		conn, err := listener.Accept()
		if err != nil {
			return err
		}
		_ = conn.Close()
	}
}

// sendToast sends a local toast notification (best-effort, non-blocking).
//
// A toast failure never fails the daemon and never affects the audit chain:
// the notifier error is swallowed after the audit entry has been written.
func (s *Server) sendToast(ctx context.Context, title, message string) error {
	if s.notifier != nil {
		_ = s.notifier.Send(ctx, title, message)
	}
	s.auditAction("toast.send", "daemon", map[string]any{
		"title":   title,
		"message": message,
	})
	return nil
}
