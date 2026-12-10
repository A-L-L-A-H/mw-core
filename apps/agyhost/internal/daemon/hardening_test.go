package daemon

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/A-L-L-A-H/mw-agyhost/internal/config"
)

// TestNewServerReportsAuditInitFailure proves a failure to create the audit
// log is not silently discarded: the daemon fails closed at Start instead of
// running without an audit trail.
func TestNewServerReportsAuditInitFailure(t *testing.T) {
	base := t.TempDir()
	// A regular file where the audit directory must be: MkdirAll fails.
	blocker := filepath.Join(base, "audit")
	if err := os.WriteFile(blocker, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	s := NewServer(cfg, base)
	if s == nil {
		t.Fatal("expected a server instance")
	}
	if s.InitError() == nil {
		t.Fatal("expected an init error for the unusable audit directory")
	}
	if err := s.Start(context.Background()); err == nil {
		t.Fatal("Start must fail closed when initialization failed")
	}
}

// TestAuditAppendFailureIsSurfaced proves a failed audit append is not
// swallowed: the daemon records the first failure and exposes it.
func TestAuditAppendFailureIsSurfaced(t *testing.T) {
	tmpDir := t.TempDir()
	cfg := config.Default()
	s := NewServer(cfg, tmpDir)
	if s.InitError() != nil {
		t.Fatalf("unexpected init error: %v", s.InitError())
	}
	// Replace the audit log path with an unusable directory so Append fails.
	if err := os.RemoveAll(filepath.Join(tmpDir, "audit")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "audit"), []byte("blocked"), 0o600); err != nil {
		t.Fatal(err)
	}
	s.auditAction("test.event", "tester", nil)
	if s.AuditError() == nil {
		t.Fatal("expected the audit append failure to be surfaced")
	}
}

// TestVerifyAuditChainDetectsTampering proves the daemon exposes the audit
// chain verification result.
func TestVerifyAuditChainDetectsTampering(t *testing.T) {
	tmpDir := t.TempDir()
	cfg := config.Default()
	s := NewServer(cfg, tmpDir)
	if err := s.VerifyAuditChain(); err != nil {
		t.Fatalf("expected a clean chain, got %v", err)
	}
	s.auditAction("test.event", "tester", map[string]any{"n": 1})
	if err := s.VerifyAuditChain(); err != nil {
		t.Fatalf("expected a clean chain after append, got %v", err)
	}
	path := filepath.Join(tmpDir, "audit", "audit.jsonl")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	tampered := strings.Replace(string(raw), `"n":1`, `"n":7`, 1)
	if tampered == string(raw) {
		t.Fatal("expected to tamper with the audit payload")
	}
	if err := os.WriteFile(path, []byte(tampered), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.VerifyAuditChain(); err == nil {
		t.Fatal("expected audit chain verification to fail after tampering")
	}
}
