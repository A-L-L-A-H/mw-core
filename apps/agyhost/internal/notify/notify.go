// Package notify provides local desktop toast notifications.
//
// The package is deliberately split into a platform-neutral core (this file),
// a Windows backend (notify_windows.go) and a no-op backend for other
// platforms (notify_other.go). The core owns the toast XML builder and the
// Notifier seam so both the daemon and the tests can exercise the content
// logic on any platform.
package notify

import (
	"context"
	"errors"
	"strings"
)

// ErrToastUnsupported is returned when the running platform has no toast
// backend (for example Linux CI).
var ErrToastUnsupported = errors.New("toast notifications unsupported on this platform")

// ErrToastDisabled is returned when toast notifications are disabled by
// configuration.
var ErrToastDisabled = errors.New("toast notifications disabled by config")

// Config controls the toast backend.
type Config struct {
	// Enabled gates every toast. A disabled notifier never touches the
	// platform notification APIs.
	Enabled bool
	// AppID is the Windows Application User Model ID used by the toast
	// backend. It must match the installed shortcut's AUMID for the toast to
	// be attributed to the application rather than to the shell helper.
	AppID string
}

// DefaultAppID is the AUMID used when Config.AppID is empty.
const DefaultAppID = "A-L-L-A-H.AGYHost"

// Notifier raises a toast notification. Implementations must never panic and
// must return an error rather than terminating the process.
type Notifier interface {
	Send(ctx context.Context, title, message string) error
}

// BuildToastXML renders the Windows Adaptive Toast document for a title and
// message. All interpolated content is XML-escaped, so a hostile service name
// or message body cannot inject markup into the toast document.
func BuildToastXML(title, message string) string {
	return `<toast><visual><binding template="ToastGeneric"><text>` +
		escapeXML(title) +
		`</text><text>` +
		escapeXML(message) +
		`</text></binding></visual></toast>`
}

// escapeXML escapes the five XML predefined entities.
//
// The replacements are written with explicit byte literals so the source
// stays unambiguous regardless of editor or transport escaping.
func escapeXML(s string) string {
	const (
		amp  = "&"
		lt   = "<"
		gt   = ">"
		quo  = `"`
		apos = "'"
	)
	s = strings.ReplaceAll(s, amp, amp+"amp;")
	s = strings.ReplaceAll(s, lt, amp+"lt;")
	s = strings.ReplaceAll(s, gt, amp+"gt;")
	s = strings.ReplaceAll(s, quo, amp+"quot;")
	s = strings.ReplaceAll(s, apos, amp+"apos;")
	return s
}
