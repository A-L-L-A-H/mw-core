package daemon

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/A-L-L-A-H/mw-agyhost/internal/config"
	"github.com/A-L-L-A-H/mw-agyhost/internal/notify"
)

// recordingNotifier captures every toast the daemon raises.
type recordingNotifier struct {
	calls []string
	err   error
}

func (r *recordingNotifier) Send(ctx context.Context, title, message string) error {
	r.calls = append(r.calls, title+" | "+message)
	return r.err
}

func newTestServer(t *testing.T) *Server {
	t.Helper()
	dir := t.TempDir()
	s := NewServer(config.Default(), dir)
	if err := s.InitError(); err != nil {
		t.Fatalf("server init failed: %v", err)
	}
	return s
}

// TestSendToastRaisesAndAudits proves the toast path is wired and that the
// audit entry survives.
func TestSendToastRaisesAndAudits(t *testing.T) {
	s := newTestServer(t)
	rec := &recordingNotifier{}
	s.notifier = rec

	if err := s.sendToast(context.Background(), "T", "M"); err != nil {
		t.Fatalf("sendToast returned error: %v", err)
	}
	if len(rec.calls) != 1 {
		t.Fatalf("expected 1 toast, got %d: %v", len(rec.calls), rec.calls)
	}
	if rec.calls[0] != "T | M" {
		t.Fatalf("unexpected toast payload: %q", rec.calls[0])
	}
	if err := s.AuditError(); err != nil {
		t.Fatalf("audit trail broken by toast: %v", err)
	}
}

// TestSendToastFailureIsSoft proves a failing notifier never breaks the
// daemon or the audit chain.
func TestSendToastFailureIsSoft(t *testing.T) {
	s := newTestServer(t)
	s.notifier = &recordingNotifier{err: errors.New("boom")}

	if err := s.sendToast(context.Background(), "T", "M"); err != nil {
		t.Fatalf("sendToast must swallow notifier failures, got %v", err)
	}
	if err := s.AuditError(); err != nil {
		t.Fatalf("audit trail broken by failed toast: %v", err)
	}
}

// TestSendToastNilNotifierIsSafe proves a daemon built without a notifier
// (for example an early constructor failure) never panics.
func TestSendToastNilNotifierIsSafe(t *testing.T) {
	s := newTestServer(t)
	s.notifier = nil
	if err := s.sendToast(context.Background(), "T", "M"); err != nil {
		t.Fatalf("sendToast returned error: %v", err)
	}
}

// TestApprovalRequestRaisesToast proves the approval-pending event raises a
// toast.
func TestApprovalRequestRaisesToast(t *testing.T) {
	s := newTestServer(t)
	rec := &recordingNotifier{}
	s.notifier = rec

	if _, err := s.RequestApproval("update.apply"); err != nil {
		t.Fatalf("RequestApproval failed: %v", err)
	}
	if len(rec.calls) != 1 {
		t.Fatalf("expected 1 approval toast, got %d: %v", len(rec.calls), rec.calls)
	}
	want := "AGY Host — approval pending | An action needs your approval: update.apply"
	if rec.calls[0] != want {
		t.Fatalf("unexpected approval toast payload: %q, want %q", rec.calls[0], want)
	}
}

// TestToastEnabledFromEnv proves the toast toggle is fail-closed: only an
// explicit affirmative value enables toasts.
func TestToastEnabledFromEnv(t *testing.T) {
	cases := map[string]bool{
		"":      false,
		"0":     false,
		"false": false,
		"no":    false,
		"off":   false,
		"1":     true,
		"true":  true,
		"YES":   true,
		"on":    true,
		" true": true,
	}
	for value, want := range cases {
		t.Setenv("AGY_HOST_TOASTS", value)
		if got := toastEnabledFromEnv(); got != want {
			t.Fatalf("AGY_HOST_TOASTS=%q: expected %v, got %v", value, want, got)
		}
	}
}

// TestNewServerToastDisabledByDefault proves toasts stay off unless a user
// explicitly opts in.
func TestNewServerToastDisabledByDefault(t *testing.T) {
	if _, ok := os.LookupEnv("AGY_HOST_TOASTS"); ok {
		t.Skip("AGY_HOST_TOASTS is set in the environment")
	}
	s := newTestServer(t)
	if s.notifier == nil {
		t.Fatal("daemon must always have a notifier")
	}
	// The disabled default must surface as ErrToastDisabled when used.
	if err := s.notifier.Send(context.Background(), "T", "M"); !errors.Is(err, notify.ErrToastDisabled) {
		t.Fatalf("expected ErrToastDisabled by default, got %v", err)
	}
}
