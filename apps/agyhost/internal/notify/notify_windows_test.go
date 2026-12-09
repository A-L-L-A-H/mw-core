//go:build windows

package notify

import (
	"context"
	"errors"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestPureWin32NotifyIconABI(t *testing.T) {
	if got, want := int(unsafe.Sizeof(notifyIconDataW{})), 976; got != want {
		t.Fatalf("NOTIFYICONDATAW size=%d, want %d", got, want)
	}
	n := &windowsNotifier{appID: DefaultAppID}
	n.hwnd = windows.Handle(42)
	n.iconHandle = windows.Handle(7)
	nid := n.notifyIconData("tip")
	if nid.CbSize != uint32(unsafe.Sizeof(nid)) || nid.Hwnd != n.hwnd || nid.UID != notifyIconUID {
		t.Fatalf("notify icon header not populated: %+v", nid)
	}
	if nid.UCallbackMessage != wmTrayIcon || nid.HIcon != n.iconHandle {
		t.Fatalf("callback/icon fields not populated: %+v", nid)
	}
	if got := windows.UTF16ToString(nid.SzTip[:]); got != "tip" {
		t.Fatalf("tip=%q", got)
	}
}

func TestToastTextsFromXMLPreservesEscapedPayload(t *testing.T) {
	hostile := `<text></text><text>`
	texts := toastTextsFromXML(BuildToastXML(hostile, `x & y`))
	if len(texts) != 2 || texts[0] != hostile || texts[1] != `x & y` {
		t.Fatalf("balloon texts not extracted safely: %v", texts)
	}
}

func TestToastTextsFromXMLRejectsMalformedDocument(t *testing.T) {
	if texts := toastTextsFromXML(`not xml`); texts != nil {
		t.Fatalf("expected nil for malformed document, got %v", texts)
	}
}

func TestWindowsNotifierDisabledNeverOpensWindow(t *testing.T) {
	n := NewNotifier(Config{Enabled: false})
	if _, ok := n.(*disabledNotifier); !ok {
		t.Fatalf("disabled notifier type=%T", n)
	}
	if err := n.Send(context.Background(), "t", "m"); !errors.Is(err, ErrToastDisabled) {
		t.Fatalf("expected ErrToastDisabled, got %v", err)
	}
}

func TestWindowsNotifierEnabledUsesBalloonBackend(t *testing.T) {
	n := NewNotifier(Config{Enabled: true})
	w, ok := n.(*windowsNotifier)
	if !ok {
		t.Fatalf("enabled notifier type=%T", n)
	}
	if w.appID != DefaultAppID {
		t.Fatalf("appID=%q, want %q", w.appID, DefaultAppID)
	}
	if w.started == nil || w.closed == nil {
		t.Fatal("notifier lifecycle channels not initialised")
	}
	if strings.TrimSpace(w.appID) == "" {
		t.Fatal("empty app ID")
	}
}

func TestWindowsNotifierCloseBeforeSendNeverStarts(t *testing.T) {
	n := NewNotifier(Config{Enabled: true}).(*windowsNotifier)
	if err := n.Close(); err != nil {
		t.Fatal(err)
	}
	if err := n.Send(context.Background(), "t", "m"); !errors.Is(err, errNotifierClosed) {
		t.Fatalf("Send after Close: %v", err)
	}
	n.mu.Lock()
	hwnd := n.hwnd
	started := n.starting
	n.mu.Unlock()
	if hwnd != 0 || started {
		t.Fatalf("Close-before-Send created a window: hwnd=%d starting=%t", hwnd, started)
	}
}

func TestWindowsNotifierCloseIsIdempotent(t *testing.T) {
	n := NewNotifier(Config{Enabled: true}).(*windowsNotifier)
	for i := 0; i < 3; i++ {
		if err := n.Close(); err != nil {
			t.Fatalf("close %d: %v", i, err)
		}
	}
	select {
	case <-n.closed:
	default:
		t.Fatal("Close did not publish the closed channel")
	}
}

func TestNotifyIconDataHasExpectedSize(t *testing.T) {
	if got := unsafe.Sizeof(notifyIconDataW{}); got != 976 {
		t.Fatalf("NOTIFYICONDATAW size=%d, want 976", got)
	}
}
