//go:build windows

// Package tray implements the native AGY Host notification-area shell.
//
// The Windows implementation is pure Go: every Win32 entry point is resolved
// lazily through golang.org/x/sys/windows LazyDLL, so the binary builds with
// CGO_ENABLED=0 and never spawns a helper process.
package tray

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/A-L-L-A-H/mw-agyhost/internal/discovery"
)

var (
	modUser32   = windows.NewLazySystemDLL("user32.dll")
	modKernel32 = windows.NewLazySystemDLL("kernel32.dll")
	modShell32  = windows.NewLazySystemDLL("shell32.dll")
	modGdi32    = windows.NewLazySystemDLL("gdi32.dll")

	procRegisterClassExW       = newProc(modUser32, "RegisterClassExW")
	procCreateWindowExW        = newProc(modUser32, "CreateWindowExW")
	procDefWindowProcW         = newProc(modUser32, "DefWindowProcW")
	procGetMessageW            = newProc(modUser32, "GetMessageW")
	procDispatchMessageW       = newProc(modUser32, "DispatchMessageW")
	procPostMessageW           = newProc(modUser32, "PostMessageW")
	procDestroyWindow          = newProc(modUser32, "DestroyWindow")
	procUnregisterClassW       = newProc(modUser32, "UnregisterClassW")
	procLoadIconW              = newProc(modUser32, "LoadIconW")
	procLoadCursorW            = newProc(modUser32, "LoadCursorW")
	procGetModuleHandleW       = newProc(modKernel32, "GetModuleHandleW")
	procSetWindowLongPtrW      = newProc(modUser32, "SetWindowLongPtrW")
	procRegisterWindowMessageW = newProc(modUser32, "RegisterWindowMessageW")
	procSetProcessDPIAware     = newProc(modUser32, "SetProcessDPIAware")
	procTrackPopupMenu         = newProc(modUser32, "TrackPopupMenu")
	procCreatePopupMenu        = newProc(modUser32, "CreatePopupMenu")
	procAppendMenuW            = newProc(modUser32, "AppendMenuW")
	procDestroyMenu            = newProc(modUser32, "DestroyMenu")
	procGetCursorPos           = newProc(modUser32, "GetCursorPos")
	procSetForegroundWindow    = newProc(modUser32, "SetForegroundWindow")
	procPostQuitMessage        = newProc(modUser32, "PostQuitMessage")
	procFillRect               = newProc(modUser32, "FillRect")
	procRectangle              = newProc(modGdi32, "Rectangle")

	procShellNotifyIconW = newProc(modShell32, "Shell_NotifyIconW")
	procShellExecuteW    = newProc(modShell32, "ShellExecuteW")

	procCreateDCW          = newProc(modGdi32, "CreateDCW")
	procCreateCompatibleDC = newProc(modGdi32, "CreateCompatibleDC")
	procDeleteDC           = newProc(modGdi32, "DeleteDC")
	procSelectObject       = newProc(modGdi32, "SelectObject")
	procDeleteObject       = newProc(modGdi32, "DeleteObject")
	procCreateSolidBrush   = newProc(modGdi32, "CreateSolidBrush")
	procEllipse            = newProc(modGdi32, "Ellipse")
	procCreateDIBSection   = newProc(modGdi32, "CreateDIBSection")
	procCreateIconIndirect = newProc(modUser32, "CreateIconIndirect")
	procDestroyIcon        = newProc(modUser32, "DestroyIcon")
	procTextOutW           = newProc(modGdi32, "TextOutW")
	procSetTextColor       = newProc(modGdi32, "SetTextColor")
	procSetBkMode          = newProc(modGdi32, "SetBkMode")
)

// procRef records the owning DLL of a lazily resolved Win32 entry point.
// The pairing is captured at declaration time so it can be verified without
// duplicating the list in a second place.
type procRef struct {
	dll  string
	name string
	proc *windows.LazyProc
}

var (
	procMu   sync.Mutex
	procRefs []procRef
)

// newProc binds name to dll and records the (DLL, procedure) pairing for
// verification. Binding through this helper keeps every entry point listed
// in one registry, so a procedure accidentally attached to the wrong DLL is
// caught by the regression test instead of panicking at runtime.
func newProc(dll *windows.LazyDLL, name string) *windows.LazyProc {
	p := dll.NewProc(name)
	procMu.Lock()
	procRefs = append(procRefs, procRef{dll: dll.Name, name: name, proc: p})
	procMu.Unlock()
	return p
}

// procBindings returns a snapshot of every recorded (DLL, procedure) pair.
func procBindings() []procRef {
	procMu.Lock()
	defer procMu.Unlock()
	out := make([]procRef, len(procRefs))
	copy(out, procRefs)
	return out
}

// resolveProcs verifies that every lazily bound Win32 entry point can be
// resolved in the DLL it was declared against. LazyProc.Call panics when a
// procedure cannot be found, so the full set is resolved up front: a
// mis-assigned procedure then degrades to a clear error message instead of
// taking the whole process down.
func resolveProcs() error {
	for _, b := range procBindings() {
		if err := b.proc.Find(); err != nil {
			return fmt.Errorf("resolve %s!%s: %w", b.dll, b.name, err)
		}
	}
	return nil
}

// trayClassName is the registered Win32 window class for the hidden tray window.
const trayClassName = "AGYHostTrayClass"

const (
	// Window messages.
	WM_DESTROY       = 0x0002
	WM_CLOSE         = 0x0010
	WM_SETTINGCHANGE = 0x001A
	WM_DPICHANGED    = 0x02E0
	WM_USER          = 0x0400
	WM_TRAYICON      = WM_USER + 1
	WM_LBUTTONUP     = 0x0202
	WM_RBUTTONUP     = 0x0205
	WM_CONTEXTMENU   = 0x007B

	// Window styles.
	WS_POPUP         = 0x80000000
	WS_EX_TOOLWINDOW = 0x00000080
	WS_EX_NOACTIVATE = 0x08000000
	CS_HREDRAW       = 0x0002
	CS_VREDRAW       = 0x0001

	IDI_APPLICATION = 32512
	IDC_ARROW       = 32512
	COLOR_WINDOW    = 5
	HWND_MESSAGE    = ^uintptr(2)
	GWLP_USERDATA   = ^uintptr(20)

	// Shell_NotifyIcon.
	NIM_ADD        = 0x00000000
	NIM_MODIFY     = 0x00000001
	NIM_DELETE     = 0x00000002
	NIM_SETVERSION = 0x00000004

	NIF_MESSAGE = 0x00000001
	NIF_ICON    = 0x00000002
	NIF_TIP     = 0x00000004
	NIF_SHOWTIP = 0x00000080

	NOTIFYICON_VERSION_4 = 4

	// Context menu.
	TPM_LEFTALIGN   = 0x0000
	TPM_RIGHTBUTTON = 0x0002
	TPM_RETURNCMD   = 0x0100
	MF_STRING       = 0x00000000
	MF_SEPARATOR    = 0x00000800

	// GDI.
	DIB_RGB_COLORS = 0
	BI_RGB         = 0
	TRANSPARENT    = 1
)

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

type rect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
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

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type bitmapInfo struct {
	Header bitmapInfoHeader
	Colors [2]uint32
}

type iconInfo struct {
	FiBitmap   windows.Handle
	FiMask     windows.Handle
	FiXHotspot uint32
	FiYHotspot uint32
}

// App is the native notification-area shell.
type App struct {
	webAddr string
	radar   *discovery.Radar

	menu  *Menu
	badge Badge

	mu     sync.Mutex
	badgeM sync.Mutex
	iconM  sync.Mutex

	hwnd       windows.Handle
	classAtom  uint16
	hInstance  windows.Handle
	trayUID    uint32
	trayAdded  bool
	cleanedUp  bool
	taskbarMsg uint32
	icons      map[iconCacheKey]windows.Handle
}

// iconCacheKey includes the pending count because the approval badge overlays
// the count directly on the icon. Keying by status alone would serve a stale
// numeral after the count changed.
type iconCacheKey struct {
	Status Status
	Count  int
}

// New creates the tray application shell bound to the local WebHost address.
func New(webAddr string, radar *discovery.Radar) *App {
	return &App{
		webAddr: webAddr,
		radar:   radar,
		menu:    NewMenu(),
		badge:   Healthy(),
		trayUID: 1,
		icons:   make(map[iconCacheKey]windows.Handle),
	}
}

// Menu exposes the platform-neutral context menu model.
func (a *App) Menu() *Menu { return a.menu }

// Badge returns the current status badge.
func (a *App) Badge() Badge {
	a.badgeM.Lock()
	defer a.badgeM.Unlock()
	return a.badge
}

// SetBadge updates the status badge and repaints the notification icon.
func (a *App) SetBadge(b Badge) {
	a.badgeM.Lock()
	a.badge = b
	a.badgeM.Unlock()
	a.updateTrayIcon()
}

// SetAction registers the callback invoked when the named menu action fires.
func (a *App) SetAction(action string, fn ActionFunc) {
	a.menu.SetAction(action, fn)
}

// OpenURL opens the given URL in the default browser.
func (a *App) OpenURL(url string) {
	a.openURL(url)
}

// Run installs the notification icon and pumps Win32 messages until the
// context is cancelled. A native initialisation failure is returned to the
// caller instead of being silently degraded to a console stub.
func (a *App) Run(ctx context.Context) error {
	if a.radar != nil {
		a.radar.ScanOnce()
	}

	// Lock the goroutine to the OS thread for the lifetime of Run so all
	// Win32 calls (window creation, message pump, tray icon) run on the same
	// thread. Unlock is deferred so it runs even when initTray fails.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// shutdown is registered before initTray so partial Win32 state (hidden
	// window, registered class, tray icon, cached HICONs) is released on both
	// the success and failure paths. removeTrayIcon is idempotent and safe
	// when hwnd/classAtom are still zero.
	defer a.shutdown()

	if err := a.initTray(); err != nil {
		return fmt.Errorf("tray: native notification area init failed (UI %s/chat): %w", a.webAddr, err)
	}

	a.messagePump(ctx)
	return nil
}

// initTray creates the hidden tray window and installs the notification
// icon. Any Win32 failure - including a procedure that cannot be resolved in
// the DLL it was declared against - is returned as an error. The panic
// guard below is the last line of defence: windows.LazyProc.Call panics when
// a procedure is missing, and a crashed host is unusable, so the panic is
// converted into the same error channel used for ordinary init failures.
func (a *App) initTray() (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("Win32 initialisation panic: %v", r)
		}
	}()

	// Resolve every entry point before touching Win32 so a mis-assigned
	// procedure reports a precise error instead of panicking mid-init.
	if err := resolveProcs(); err != nil {
		return fmt.Errorf("resolve Win32 procedures: %w", err)
	}

	runtime.LockOSThread()

	procSetProcessDPIAware.Call()

	hInst, _, _ := procGetModuleHandleW.Call(0)
	a.hInstance = windows.Handle(hInst)

	className, err := windows.UTF16PtrFromString(trayClassName)
	if err != nil {
		return fmt.Errorf("class name: %w", err)
	}
	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		Style:         CS_HREDRAW | CS_VREDRAW,
		LpfnWndProc:   windows.NewCallback(a.wndProc),
		HInstance:     a.hInstance,
		HCursor:       windows.Handle(loadCursor(0, IDC_ARROW)),
		HbrBackground: windows.Handle(COLOR_WINDOW + 1),
		LpszClassName: className,
	}
	atom, _, _ := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	if atom == 0 {
		return errors.New("RegisterClassExW failed")
	}
	a.classAtom = uint16(atom)

	hwnd, _, _ := procCreateWindowExW.Call(
		uintptr(WS_EX_TOOLWINDOW|WS_EX_NOACTIVATE),
		uintptr(unsafe.Pointer(className)),
		0,
		uintptr(WS_POPUP),
		0, 0, 0, 0,
		uintptr(HWND_MESSAGE),
		0,
		uintptr(a.hInstance),
		0,
	)
	if hwnd == 0 {
		return errors.New("CreateWindowExW failed")
	}
	a.hwnd = windows.Handle(hwnd)

	// Keep the App pointer reachable from the window procedure.
	procSetWindowLongPtrW.Call(uintptr(a.hwnd), uintptr(GWLP_USERDATA), uintptr(unsafe.Pointer(a)))

	msgName, err := windows.UTF16PtrFromString("TaskbarCreated")
	if err != nil {
		return fmt.Errorf("TaskbarCreated message: %w", err)
	}
	ret, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(msgName)))
	if ret != 0 {
		a.taskbarMsg = uint32(ret)
	}

	return a.addTrayIcon()
}

func (a *App) addTrayIcon() error {
	badge := a.Badge()
	icon, err := a.iconFor(badge.Status, badge.PendingCount())
	if err != nil {
		return fmt.Errorf("status icon: %w", err)
	}

	nid := notifyIconDataW{
		CbSize:           uint32(unsafe.Sizeof(notifyIconDataW{})),
		Hwnd:             a.hwnd,
		UID:              a.trayUID,
		UFlags:           NIF_MESSAGE | NIF_ICON | NIF_TIP | NIF_SHOWTIP,
		UCallbackMessage: WM_TRAYICON,
		HIcon:            icon,
	}
	copyUTF16(nid.SzTip[:], a.trayTooltip(badge))

	ret, _, _ := procShellNotifyIconW.Call(NIM_ADD, uintptr(unsafe.Pointer(&nid)))
	if ret == 0 {
		return errors.New("Shell_NotifyIconW(NIM_ADD) failed")
	}
	a.trayAdded = true

	nid.UFlags = 0
	nid.UTimeout = NOTIFYICON_VERSION_4
	if ret, _, _ = procShellNotifyIconW.Call(NIM_SETVERSION, uintptr(unsafe.Pointer(&nid))); ret == 0 {
		return errors.New("Shell_NotifyIconW(NIM_SETVERSION) failed")
	}
	return nil
}

func (a *App) updateTrayIcon() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.trayAdded || a.hwnd == 0 {
		return
	}

	badge := a.Badge()
	icon, err := a.iconFor(badge.Status, badge.PendingCount())
	if err != nil {
		return
	}

	nid := notifyIconDataW{
		CbSize:           uint32(unsafe.Sizeof(notifyIconDataW{})),
		Hwnd:             a.hwnd,
		UID:              a.trayUID,
		UFlags:           NIF_ICON | NIF_TIP | NIF_SHOWTIP,
		UCallbackMessage: WM_TRAYICON,
		HIcon:            icon,
	}
	copyUTF16(nid.SzTip[:], a.trayTooltip(badge))

	procShellNotifyIconW.Call(NIM_MODIFY, uintptr(unsafe.Pointer(&nid)))
}

// iconFor returns a cached notification icon for the given status and count.
// Icons are generated with GDI so the tray is not limited to the stock icon.
func (a *App) iconFor(status Status, count int) (windows.Handle, error) {
	a.iconM.Lock()
	defer a.iconM.Unlock()

	key := iconCacheKey{Status: status, Count: count}
	if h, ok := a.icons[key]; ok && h != 0 {
		return h, nil
	}
	color, ok := statusColors[status]
	if !ok {
		color = statusColors[StatusHealthy]
	}
	h, err := createStatusIcon(status, count, color)
	if err != nil {
		// Fall back to the stock application icon rather than losing the tray.
		if fallback := windows.Handle(loadIcon(0, IDI_APPLICATION)); fallback != 0 {
			a.icons[key] = fallback
			return fallback, nil
		}
		return 0, err
	}
	a.icons[key] = h
	return h, nil
}

func (a *App) showContextMenu() {
	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return
	}
	defer procDestroyMenu.Call(hMenu)

	items := a.menu.Menu()
	for i, item := range items {
		label, err := windows.UTF16PtrFromString(item.Label)
		if err != nil {
			continue
		}
		id := uintptr(i + 1)
		procAppendMenuW.Call(hMenu, uintptr(MF_STRING), id, uintptr(unsafe.Pointer(label)))
		if i < len(items)-1 && item.Action != ActionQuit {
			procAppendMenuW.Call(hMenu, uintptr(MF_SEPARATOR), 0, 0)
		}
	}

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))

	procSetForegroundWindow.Call(uintptr(a.hwnd))
	cmd, _, _ := procTrackPopupMenu.Call(
		hMenu,
		uintptr(TPM_LEFTALIGN|TPM_RIGHTBUTTON|TPM_RETURNCMD),
		uintptr(pt.X),
		uintptr(pt.Y),
		0,
		uintptr(a.hwnd),
		0,
	)

	if cmd > 0 && int(cmd)-1 < len(items) {
		item := items[int(cmd)-1]
		if item.ActionFunc != nil {
			item.ActionFunc()
		}
	}
}

func (a *App) openURL(rawURL string) {
	url, err := windows.UTF16PtrFromString(rawURL)
	if err != nil {
		return
	}
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return
	}
	procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(url)),
		0,
		0,
		uintptr(1), // SW_SHOWNORMAL
	)
}

func (a *App) openChatURL() {
	a.openURL(a.webAddr + "/chat")
}

func (a *App) messagePump(ctx context.Context) {
	runtime.LockOSThread()

	// GetMessageW blocks the OS thread, so cancellation is signalled by
	// posting a close message from a watcher goroutine.
	stop := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			a.mu.Lock()
			hwnd := a.hwnd
			a.mu.Unlock()
			if hwnd != 0 {
				procPostMessageW.Call(uintptr(hwnd), uintptr(WM_CLOSE), 0, 0)
			}
		case <-stop:
		}
	}()
	defer close(stop)

	var m msg
	for {
		ret, _, _ := procGetMessageW.Call(
			uintptr(unsafe.Pointer(&m)),
			0,
			0,
			0,
		)
		if ret == 0 {
			return
		}
		if ret == ^uintptr(0) {
			continue
		}
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// wndProc is the hidden window procedure. Every argument is uintptr-sized so
// windows.NewCallback accepts it.
func (a *App) wndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	switch uint32(msg) {
	case WM_TRAYICON:
		return a.onTrayIcon(wParam, lParam)
	case WM_DPICHANGED:
		// DPI changed: repaint the icon so the shell re-renders it at the new scale.
		a.updateTrayIcon()
		return 0
	case WM_SETTINGCHANGE:
		// Theme or scale change: refresh the tooltip and icon.
		a.updateTrayIcon()
		return 0
	case WM_CLOSE:
		procDestroyWindow.Call(hwnd)
		return 0
	case WM_DESTROY:
		a.removeTrayIcon()
		procPostQuitMessage.Call(0)
		return 0
	}
	if a.taskbarMsg != 0 && uint32(msg) == a.taskbarMsg {
		// Explorer restarted: re-add the notification icon.
		a.mu.Lock()
		a.trayAdded = false
		a.mu.Unlock()
		if err := a.addTrayIcon(); err != nil {
			return 0
		}
		a.updateTrayIcon()
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return ret
}

func (a *App) onTrayIcon(wParam, lParam uintptr) uintptr {
	// With NOTIFYICON_VERSION_4 the event code is the low word of lParam and
	// the icon id is the high word.
	event := uint32(lParam & 0xFFFF)
	switch event {
	case WM_LBUTTONUP:
		a.openChatURL()
	case WM_RBUTTONUP, WM_CONTEXTMENU:
		a.showContextMenu()
	}
	return 0
}

func (a *App) removeTrayIcon() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cleanedUp {
		return
	}
	a.cleanedUp = true

	// Destroy cached icons first.
	a.iconM.Lock()
	for _, h := range a.icons {
		if h != 0 {
			procDestroyIcon.Call(uintptr(h))
		}
	}
	a.icons = make(map[iconCacheKey]windows.Handle)
	a.iconM.Unlock()

	if a.trayAdded && a.hwnd != 0 {
		nid := notifyIconDataW{
			CbSize: uint32(unsafe.Sizeof(notifyIconDataW{})),
			Hwnd:   a.hwnd,
			UID:    a.trayUID,
		}
		procShellNotifyIconW.Call(NIM_DELETE, uintptr(unsafe.Pointer(&nid)))
	}
	a.trayAdded = false

	if a.hwnd != 0 {
		procDestroyWindow.Call(uintptr(a.hwnd))
		a.hwnd = 0
	}
	if a.classAtom != 0 {
		className, err := windows.UTF16PtrFromString(trayClassName)
		if err == nil {
			procUnregisterClassW.Call(uintptr(unsafe.Pointer(className)), uintptr(a.hInstance))
		}
		a.classAtom = 0
	}
}

func (a *App) shutdown() {
	a.removeTrayIcon()
}

// statusColors maps a badge status to the notification icon fill colour.
var statusColors = map[Status]uint32{
	StatusHealthy:         0x2E7D32,
	StatusApprovalPending: 0xF9A825,
	StatusDegraded:        0xEF6C00,
	StatusKillSwitch:      0xC62828,
	StatusBusy:            0x1565C0,
}

// badgeTooltip renders the badge as human-readable text so status is never
// conveyed by colour alone.
func badgeTooltip(b Badge) string {
	switch b.Status {
	case StatusHealthy:
		return "AGY Host - Healthy"
	case StatusApprovalPending:
		return fmt.Sprintf("AGY Host - %d approval(s) pending", b.Count)
	case StatusDegraded:
		return "AGY Host - Degraded"
	case StatusKillSwitch:
		return "AGY Host - Kill Switch Engaged"
	case StatusBusy:
		return "AGY Host - Busy"
	}
	return "AGY Host"
}

// createStatusIcon renders a shape-coded 32x32 notification icon using GDI
// and converts it into an HICON. Colour remains a secondary cue only.
func createStatusIcon(status Status, count int, color uint32) (windows.Handle, error) {
	const size = 32

	dcName, err := windows.UTF16PtrFromString("DISPLAY")
	if err != nil {
		return 0, err
	}
	screenDC, _, _ := procCreateDCW.Call(uintptr(unsafe.Pointer(dcName)), 0, 0, 0)
	if screenDC == 0 {
		return 0, errors.New("CreateDCW failed")
	}
	defer procDeleteDC.Call(screenDC)

	colorDC, _, _ := procCreateCompatibleDC.Call(screenDC)
	if colorDC == 0 {
		return 0, errors.New("CreateCompatibleDC failed")
	}
	defer procDeleteDC.Call(colorDC)

	maskDC, _, _ := procCreateCompatibleDC.Call(screenDC)
	if maskDC == 0 {
		return 0, errors.New("CreateCompatibleDC(mask) failed")
	}
	defer procDeleteDC.Call(maskDC)

	colorBmp, err := createDIBSection(colorDC, size, 24)
	if err != nil {
		return 0, fmt.Errorf("color bitmap: %w", err)
	}
	defer procDeleteObject.Call(colorBmp)

	maskBmp, err := createDIBSection(maskDC, size, 1)
	if err != nil {
		return 0, fmt.Errorf("mask bitmap: %w", err)
	}
	defer procDeleteObject.Call(maskBmp)

	oldColor, _, _ := procSelectObject.Call(colorDC, colorBmp)
	defer procSelectObject.Call(colorDC, oldColor)
	oldMask, _, _ := procSelectObject.Call(maskDC, maskBmp)
	defer procSelectObject.Call(maskDC, oldMask)

	brush, _, _ := procCreateSolidBrush.Call(uintptr(color))
	if brush == 0 {
		return 0, errors.New("CreateSolidBrush failed")
	}
	defer procDeleteObject.Call(brush)

	mask := statusIconMaskFor(status)

	// Colour bitmap: painted using the platform-neutral silhouette.
	oldBrush, _, _ := procSelectObject.Call(colorDC, brush)
	drawStatusShape(colorDC, mask, brush)
	procSelectObject.Call(colorDC, oldBrush)

	if status == StatusApprovalPending && count > 0 {
		drawIconCount(colorDC, count)
	}

	// Mask bitmap: white (transparent) everywhere, black (opaque) inside the
	// shape silhouette.
	whiteBrush, _, _ := procCreateSolidBrush.Call(uintptr(0x00FFFFFF))
	if whiteBrush == 0 {
		return 0, errors.New("CreateSolidBrush(mask) failed")
	}
	defer procDeleteObject.Call(whiteBrush)
	blackBrush, _, _ := procCreateSolidBrush.Call(0)
	if blackBrush == 0 {
		return 0, errors.New("CreateSolidBrush(mask black) failed")
	}
	defer procDeleteObject.Call(blackBrush)

	oldBrush, _, _ = procSelectObject.Call(maskDC, whiteBrush)
	full := rect{Left: 0, Top: 0, Right: size, Bottom: size}
	procFillRect.Call(maskDC, uintptr(unsafe.Pointer(&full)), whiteBrush)
	procSelectObject.Call(maskDC, blackBrush)
	drawStatusMask(maskDC, mask)
	procSelectObject.Call(maskDC, oldBrush)

	info := iconInfo{FiBitmap: windows.Handle(colorBmp), FiMask: windows.Handle(maskBmp)}
	icon, _, _ := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&info)))
	if icon == 0 {
		return 0, errors.New("CreateIconIndirect failed")
	}
	return windows.Handle(icon), nil
}

// drawStatusShape paints the colour bitmap from the neutral mask. GDI
// rectangles are used in runs to guarantee that every cut-out (ring hole,
// stop bar, centre dot) is reflected in the HICON.
func drawStatusShape(dc uintptr, mask statusIconMask, brush uintptr) {
	oldBrush, _, _ := procSelectObject.Call(dc, brush)
	defer procSelectObject.Call(dc, oldBrush)
	for y := 0; y < statusIconSize; y++ {
		runStart := -1
		for x := 0; x <= statusIconSize; x++ {
			opaque := x < statusIconSize && mask[y][x]
			if opaque && runStart < 0 {
				runStart = x
			}
			if !opaque && runStart >= 0 {
				procRectangle.Call(dc, uintptr(runStart), uintptr(y), uintptr(x+1), uintptr(y+1))
				runStart = -1
			}
		}
	}
}

// drawStatusMask paints the 1-bit AND mask. White is transparent, black is
// opaque; holes in the silhouette must therefore be painted white.
func drawStatusMask(dc uintptr, mask statusIconMask) {
	white, _, _ := procCreateSolidBrush.Call(uintptr(0x00FFFFFF))
	if white == 0 {
		return
	}
	defer procDeleteObject.Call(white)
	black, _, _ := procCreateSolidBrush.Call(0)
	if black == 0 {
		return
	}
	defer procDeleteObject.Call(black)

	oldWhite, _, _ := procSelectObject.Call(dc, white)
	defer procSelectObject.Call(dc, oldWhite)
	for y := 0; y < statusIconSize; y++ {
		runStart := -1
		runOpaque := false
		for x := 0; x <= statusIconSize; x++ {
			opaque := x < statusIconSize && mask[y][x]
			if x == statusIconSize || (x < statusIconSize && mask[y][x] != runOpaque) {
				if runStart >= 0 {
					b := white
					if runOpaque {
						b = black
					}
					procSelectObject.Call(dc, b)
					procRectangle.Call(dc, uintptr(runStart), uintptr(y), uintptr(x), uintptr(y+1))
				}
				runStart = x
				runOpaque = opaque
			} else if runStart < 0 {
				runStart = x
				runOpaque = opaque
			}
		}
	}
}

func drawIconCount(dc uintptr, count int) {
	text := fmt.Sprintf("%d", count)
	if len(text) > 2 {
		text = "9+"
	}
	u, err := windows.UTF16FromString(text)
	if err != nil {
		return
	}
	procSetBkMode.Call(dc, uintptr(TRANSPARENT))
	procSetTextColor.Call(dc, uintptr(0x00FFFFFF))
	procTextOutW.Call(dc, 10, 9, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1))
}

// createDIBSection allocates a top-down DIB section of the requested size and
// bit depth, returning the HBITMAP.
func createDIBSection(dc uintptr, size int32, bitCount uint16) (uintptr, error) {
	bi := bitmapInfo{}
	bi.Header.Size = uint32(unsafe.Sizeof(bitmapInfoHeader{}))
	bi.Header.Width = size
	bi.Header.Height = -size // top-down
	bi.Header.Planes = 1
	bi.Header.BitCount = bitCount
	bi.Header.Compression = BI_RGB

	var bits uintptr
	bmp, _, _ := procCreateDIBSection.Call(
		dc,
		uintptr(unsafe.Pointer(&bi)),
		uintptr(DIB_RGB_COLORS),
		uintptr(unsafe.Pointer(&bits)),
		0,
		0,
	)
	if bmp == 0 {
		return 0, errors.New("CreateDIBSection failed")
	}
	return bmp, nil
}

func loadIcon(hInst windows.Handle, name uintptr) uintptr {
	ret, _, _ := procLoadIconW.Call(uintptr(hInst), name)
	return ret
}

func loadCursor(hInst windows.Handle, name uintptr) uintptr {
	ret, _, _ := procLoadCursorW.Call(uintptr(hInst), name)
	return ret
}

// copyUTF16 copies a NUL-terminated UTF-16 string into a fixed-size buffer.
func copyUTF16(dst []uint16, s string) {
	u, err := windows.UTF16FromString(s)
	if err != nil {
		return
	}
	n := len(u)
	if n > len(dst) {
		n = len(dst) - 1 // leave room for NUL
	}
	copy(dst, u[:n])
	dst[n] = 0
}
