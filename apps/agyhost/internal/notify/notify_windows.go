//go:build windows

// Package notify's Windows backend raises notifications via a dedicated
// message-only window and Shell_NotifyIconW balloon tips. It is pure Go:
// every Win32 entry point is resolved lazily through golang.org/x/sys/windows,
// no helper process is spawned and CGO is not required.

package notify

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modUser32   = windows.NewLazySystemDLL("user32.dll")
	modKernel32 = windows.NewLazySystemDLL("kernel32.dll")
	modShell32  = windows.NewLazySystemDLL("shell32.dll")

	procRegisterClassExW  = modUser32.NewProc("RegisterClassExW")
	procCreateWindowExW   = modUser32.NewProc("CreateWindowExW")
	procDefWindowProcW    = modUser32.NewProc("DefWindowProcW")
	procGetMessageW       = modUser32.NewProc("GetMessageW")
	procDispatchMessageW  = modUser32.NewProc("DispatchMessageW")
	procPostMessageW      = modUser32.NewProc("PostMessageW")
	procDestroyWindow     = modUser32.NewProc("DestroyWindow")
	procUnregisterClassW  = modUser32.NewProc("UnregisterClassW")
	procLoadIconW         = modUser32.NewProc("LoadIconW")
	procGetModuleHandleW  = modKernel32.NewProc("GetModuleHandleW")
	procSetWindowLongPtrW = modUser32.NewProc("SetWindowLongPtrW")
	procShellNotifyIconW  = modShell32.NewProc("Shell_NotifyIconW")
)

// procBinding ties a declared LazyProc to the DLL it must be resolved from.
// The Windows regression test walks these bindings and calls Find() on the
// REAL package variables, so a proc bound to the wrong DLL fails the test
// instead of panicking the process at first use.
type procBinding struct {
	dll  string
	name string
	proc *windows.LazyProc
}

func procBindings() []procBinding {
	return []procBinding{
		{"user32.dll", "RegisterClassExW", procRegisterClassExW},
		{"user32.dll", "CreateWindowExW", procCreateWindowExW},
		{"user32.dll", "DefWindowProcW", procDefWindowProcW},
		{"user32.dll", "GetMessageW", procGetMessageW},
		{"user32.dll", "DispatchMessageW", procDispatchMessageW},
		{"user32.dll", "PostMessageW", procPostMessageW},
		{"user32.dll", "DestroyWindow", procDestroyWindow},
		{"user32.dll", "UnregisterClassW", procUnregisterClassW},
		{"user32.dll", "LoadIconW", procLoadIconW},
		{"user32.dll", "SetWindowLongPtrW", procSetWindowLongPtrW},
		{"kernel32.dll", "GetModuleHandleW", procGetModuleHandleW},
		{"shell32.dll", "Shell_NotifyIconW", procShellNotifyIconW},
	}
}

const (
	notifyWindowClass = "AGYHostNotifyClass"

	wmDestroy  = 0x0002
	wmClose    = 0x0010
	wmUser     = 0x0400
	wmTrayIcon = wmUser + 2

	wsPopup        = 0x80000000
	wsExToolWindow = 0x00000080
	csHRedraw      = 0x0002
	csVRedraw      = 0x0001
	idiApplication = 32512
	hwndMessage    = ^uintptr(2)
	gwlpUserData   = ^uintptr(20)

	nimAdd      = 0x00000000
	nimModify   = 0x00000001
	nimDelete   = 0x00000002
	nifMessage  = 0x00000001
	nifIcon     = 0x00000002
	nifTip      = 0x00000004
	nifInfo     = 0x00000010
	nifShowTip  = 0x00000080
	nifInfoUser = 0x00000004

	notifyIconUID = 0x41475931 // "AGY1"

	notifyTip = "A-L-L-A-H AGY Host notifications"
)

var errNotifierClosed = errors.New("toast notification failed: notifier is closed")

type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     windows.Handle
	HIcon         windows.Handle
	HCursor       windows.Handle
	HbrBackground windows.Handle
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       windows.Handle
}

type point struct {
	X int32
	Y int32
}

type msg struct {
	Hwnd    windows.Handle
	Message uint32
	_       uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	_       uint32
	Pt      point
}

// notifyIconDataW is NOTIFYICONDATAW. Its fixed UTF-16 arrays must match the
// Win32 ABI; Shell_NotifyIconW reads CbSize bytes from this structure.
type notifyIconDataW struct {
	CbSize           uint32
	Hwnd             windows.Handle
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            windows.Handle
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UTimeout         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         windows.GUID
	HBalloonIcon     windows.Handle
}

// notifyResources groups every Win32 handle owned by one notifier. The
// message pump creates them on its own thread, then publishes them under mu.
type notifyResources struct {
	hInstance windows.Handle
	hwnd      windows.Handle
	icon      windows.Handle
	classAtom uint16
	iconAdded bool
}

// windowsNotifier owns a hidden message-only window and a hidden notification
// icon. The window runs on a dedicated OS thread because Win32 message queues
// are thread-affine. All shared fields are guarded by mu.
type windowsNotifier struct {
	mu         sync.Mutex
	appID      string
	starting   bool
	started    chan struct{}
	closed     chan struct{}
	closedOnce sync.Once
	closeOnce  sync.Once
	startErr   error

	hInstance  windows.Handle
	hwnd       windows.Handle
	iconHandle windows.Handle
	classAtom  uint16
}

// NewNotifier returns a Windows balloon-tip notifier honouring the config
// toggle. It never starts a window until the first Send, so a disabled or
// never-used notifier has no host side effects.
func NewNotifier(cfg Config) Notifier {
	if !cfg.Enabled {
		return &disabledNotifier{}
	}
	appID := strings.TrimSpace(cfg.AppID)
	if appID == "" {
		appID = DefaultAppID
	}
	return &windowsNotifier{
		appID:   appID,
		started: make(chan struct{}),
		closed:  make(chan struct{}),
	}
}

// Send updates the hidden icon's balloon text. BuildToastXML is retained as
// the sanitisation boundary: its two decoded text nodes become the balloon
// title and body, so hostile input cannot inject extra notification fields.
func (w *windowsNotifier) Send(ctx context.Context, title, message string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	texts := toastTextsFromXML(BuildToastXML(title, message))
	if len(texts) != 2 {
		return errors.New("toast notification failed: invalid document")
	}
	if err := w.ensureStarted(ctx); err != nil {
		return err
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	if w.isClosedLocked() {
		return errNotifierClosed
	}
	if err := w.updateBalloonLocked(texts[0], texts[1]); err != nil {
		return fmt.Errorf("toast notification failed: %w", err)
	}
	return nil
}

// ensureStarted publishes the message pump once. All state transitions are
// made under mu; the potentially blocking wait happens after the unlock.
func (w *windowsNotifier) ensureStarted(ctx context.Context) error {
	w.mu.Lock()
	if w.isClosedLocked() {
		w.mu.Unlock()
		return errNotifierClosed
	}
	select {
	case <-w.started:
		err := w.startErr
		w.mu.Unlock()
		return err
	default:
	}
	if !w.starting {
		w.starting = true
		go w.runMessagePump()
	}
	w.mu.Unlock()

	select {
	case <-w.started:
		w.mu.Lock()
		err := w.startErr
		w.mu.Unlock()
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// runMessagePump creates the window on its own OS thread and pumps messages
// until Close. Every shared field written here is guarded by mu.
func (w *windowsNotifier) runMessagePump() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	initErr := w.initWindowSafe()

	w.mu.Lock()
	w.startErr = initErr
	w.starting = false
	closed := w.isClosedLocked()
	if initErr == nil && closed {
		w.teardownLocked()
	}
	w.mu.Unlock()
	close(w.started)

	if initErr != nil {
		w.markClosedLocked()
		return
	}
	if closed {
		return
	}

	defer func() {
		w.mu.Lock()
		w.teardownLocked()
		w.mu.Unlock()
	}()

	for {
		var m msg
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			// -1 indicates a failure; either way the pump must stop.
			return
		}
		switch m.Message {
		case wmTrayIcon:
			// The hidden icon is never clicked; a new Send overwrites the tip.
		case wmClose, wmDestroy:
			return
		default:
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
	}
}

// initWindowSafe creates the Win32 resources and publishes them atomically.
// A missing procedure or other Win32 panic becomes an error, never a process
// crash. If creation fails after RegisterClassExW, createNotifyWindow unregisters
// the class and destroys any partially created window/icon (S5).
func (w *windowsNotifier) initWindowSafe() (err error) {
	var res notifyResources
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("Win32 initialisation panic: %v", r)
		}
		w.mu.Lock()
		if err == nil {
			w.hInstance = res.hInstance
			w.hwnd = res.hwnd
			w.iconHandle = res.icon
			w.classAtom = res.classAtom
		} else {
			w.hInstance = 0
			w.hwnd = 0
			w.iconHandle = 0
			w.classAtom = 0
		}
		closed := w.isClosedLocked()
		w.mu.Unlock()
		if err == nil && closed {
			w.teardown()
		}
	}()
	res, err = w.createNotifyWindow()
	return err
}

func (w *windowsNotifier) createNotifyWindow() (res notifyResources, err error) {
	hInst, _, _ := procGetModuleHandleW.Call(0)
	res.hInstance = windows.Handle(hInst)

	className, err := windows.UTF16PtrFromString(notifyWindowClass)
	if err != nil {
		return res, fmt.Errorf("class name: %w", err)
	}
	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		Style:         csHRedraw | csVRedraw,
		LpfnWndProc:   windows.NewCallback(wndProc),
		HInstance:     res.hInstance,
		LpszClassName: className,
	}
	atom, _, _ := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	if atom == 0 {
		return res, errors.New("RegisterClassExW failed")
	}
	res.classAtom = uint16(atom)
	defer func() {
		if err == nil {
			return
		}
		// Unwind every resource created so far. A failed startup must not leak
		// a window class, a message-only window or a shell notification icon.
		if res.iconAdded {
			nid := buildNotifyIconData(res.hwnd, res.icon, "")
			_, _, _ = procShellNotifyIconW.Call(uintptr(nimDelete), uintptr(unsafe.Pointer(&nid)))
			res.iconAdded = false
		}
		if res.hwnd != 0 {
			procDestroyWindow.Call(uintptr(res.hwnd))
			res.hwnd = 0
		}
		if res.classAtom != 0 {
			classPtr, nameErr := windows.UTF16PtrFromString(notifyWindowClass)
			if nameErr == nil {
				procUnregisterClassW.Call(uintptr(unsafe.Pointer(classPtr)), uintptr(res.hInstance))
			}
			res.classAtom = 0
		}
	}()

	hwnd, _, _ := procCreateWindowExW.Call(
		uintptr(wsExToolWindow),
		uintptr(unsafe.Pointer(className)),
		0,
		uintptr(wsPopup),
		0, 0, 0, 0,
		uintptr(hwndMessage),
		0,
		uintptr(res.hInstance),
		0,
	)
	if hwnd == 0 {
		return res, errors.New("CreateWindowExW failed")
	}
	res.hwnd = windows.Handle(hwnd)
	procSetWindowLongPtrW.Call(uintptr(res.hwnd), uintptr(gwlpUserData), uintptr(unsafe.Pointer(w)))

	iconRet, _, _ := procLoadIconW.Call(0, idiApplication)
	if iconRet == 0 {
		return res, errors.New("LoadIconW failed")
	}
	res.icon = windows.Handle(iconRet)

	nid := buildNotifyIconData(res.hwnd, res.icon, notifyTip)
	ok, _, callErr := procShellNotifyIconW.Call(uintptr(nimAdd), uintptr(unsafe.Pointer(&nid)))
	if ok == 0 {
		return res, fmt.Errorf("Shell_NotifyIconW(NIM_ADD) failed: %v", callErr)
	}
	res.iconAdded = true
	return res, nil
}

func buildNotifyIconData(hwnd, icon windows.Handle, tip string) notifyIconDataW {
	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.Hwnd = hwnd
	nid.UID = notifyIconUID
	nid.HIcon = icon
	nid.UCallbackMessage = wmTrayIcon
	copy(nid.SzTip[:], windows.StringToUTF16(tip))
	return nid
}

// notifyIconData is retained for tests; production paths call
// buildNotifyIconData under mu instead of re-entering the lock.
func (w *windowsNotifier) notifyIconData(tip string) notifyIconDataW {
	w.mu.Lock()
	defer w.mu.Unlock()
	return buildNotifyIconData(w.hwnd, w.iconHandle, tip)
}

func (w *windowsNotifier) updateBalloonLocked(title, message string) error {
	nid := buildNotifyIconData(w.hwnd, w.iconHandle, notifyTip)
	nid.UFlags = nifMessage | nifIcon | nifTip | nifInfo | nifShowTip
	copy(nid.SzInfoTitle[:], windows.StringToUTF16(title))
	copy(nid.SzInfo[:], windows.StringToUTF16(message))
	nid.DwInfoFlags = nifInfoUser
	ok, _, callErr := procShellNotifyIconW.Call(uintptr(nimModify), uintptr(unsafe.Pointer(&nid)))
	if ok == 0 {
		return fmt.Errorf("Shell_NotifyIconW(NIM_MODIFY) failed: %v", callErr)
	}
	return nil
}

// teardown releases every Win32 resource. Callers must hold mu.
func (w *windowsNotifier) teardownLocked() {
	if w.hwnd != 0 {
		nid := buildNotifyIconData(w.hwnd, w.iconHandle, "")
		_, _, _ = procShellNotifyIconW.Call(uintptr(nimDelete), uintptr(unsafe.Pointer(&nid)))
		procDestroyWindow.Call(uintptr(w.hwnd))
		w.hwnd = 0
	}
	if w.classAtom != 0 {
		classPtr, err := windows.UTF16PtrFromString(notifyWindowClass)
		if err == nil {
			procUnregisterClassW.Call(uintptr(unsafe.Pointer(classPtr)), uintptr(w.hInstance))
		}
		w.classAtom = 0
	}
	w.iconHandle = 0
	w.hInstance = 0
	w.markClosedLocked()
}

func (w *windowsNotifier) teardown() {
	w.mu.Lock()
	w.teardownLocked()
	w.mu.Unlock()
}

func (w *windowsNotifier) isClosedLocked() bool {
	select {
	case <-w.closed:
		return true
	default:
		return false
	}
}

func (w *windowsNotifier) markClosedLocked() {
	w.closedOnce.Do(func() { close(w.closed) })
}

// Close removes the hidden icon and stops the message pump. It is idempotent
// and safe before the first Send: the closed channel is closed here, so no
// waiter can be left behind and a later Send cannot create a window.
func (w *windowsNotifier) Close() error {
	w.closeOnce.Do(func() {
		w.mu.Lock()
		w.markClosedLocked()
		if w.startErr == nil && w.hwnd != 0 {
			procPostMessageW.Call(uintptr(w.hwnd), uintptr(wmClose), 0, 0)
		}
		w.mu.Unlock()
	})
	return nil
}

func wndProc(hwnd windows.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	ret, _, _ := procDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return ret
}

// toastTextsFromXML decodes the two text nodes from a BuildToastXML document.
func toastTextsFromXML(doc string) []string {
	var parsed struct {
		XMLName xml.Name `xml:"toast"`
		Visual  struct {
			Binding struct {
				Texts []string `xml:"text"`
			} `xml:"binding"`
		} `xml:"visual"`
	}
	if err := xml.Unmarshal([]byte(doc), &parsed); err != nil {
		return nil
	}
	return parsed.Visual.Binding.Texts
}

// disabledNotifier refuses every toast without touching platform APIs.
type disabledNotifier struct{}

func (d *disabledNotifier) Send(ctx context.Context, title, message string) error {
	return ErrToastDisabled
}
