//go:build windows

package tray

import (
	"testing"

	"golang.org/x/sys/windows"
)

// TestTrayProcsResolveInDeclaredDLL is the regression test for the startup
// crash where GetModuleHandleW was bound to user32.dll instead of
// kernel32.dll. windows.LazyProc.Call panics when a procedure cannot be
// found in its DLL, so every procedure declared by the tray package must
// resolve in the DLL it was declared against.
//
// Every (DLL, procedure) pair is re-resolved through
// windows.NewLazySystemDLL(dll).NewProc(name).Find(), independently of the
// package's own bindings, so a mis-assignment fails the test instead of
// panicking the process at runtime.
func TestTrayProcsResolveInDeclaredDLL(t *testing.T) {
	bindings := procBindings()
	if len(bindings) == 0 {
		t.Fatal("no tray procedure bindings were recorded")
	}

	seen := make(map[string]bool, len(bindings))
	for _, b := range bindings {
		key := b.dll + "!" + b.name
		if seen[key] {
			t.Errorf("duplicate procedure binding %s", key)
		}
		seen[key] = true

		dll := windows.NewLazySystemDLL(b.dll)
		if err := dll.NewProc(b.name).Find(); err != nil {
			t.Errorf("procedure %s does not exist in %s: %v", b.name, b.dll, err)
		}
	}
}

// TestTrayProcOwnership pins the owning DLL of each tray entry point. The
// Win32 API surface is easy to mis-assign between user32/kernel32/shell32/
// gdi32, and each mis-assignment is a latent startup panic, so the mapping
// is asserted explicitly here.
func TestTrayProcOwnership(t *testing.T) {
	want := map[string]string{
		// kernel32.dll
		"GetModuleHandleW": "kernel32.dll",
		// user32.dll
		"RegisterClassExW":       "user32.dll",
		"CreateWindowExW":        "user32.dll",
		"DefWindowProcW":         "user32.dll",
		"GetMessageW":            "user32.dll",
		"DispatchMessageW":       "user32.dll",
		"PostMessageW":           "user32.dll",
		"DestroyWindow":          "user32.dll",
		"UnregisterClassW":       "user32.dll",
		"LoadIconW":              "user32.dll",
		"LoadCursorW":            "user32.dll",
		"SetWindowLongPtrW":      "user32.dll",
		"RegisterWindowMessageW": "user32.dll",
		"SetProcessDPIAware":     "user32.dll",
		"TrackPopupMenu":         "user32.dll",
		"CreatePopupMenu":        "user32.dll",
		"AppendMenuW":            "user32.dll",
		"DestroyMenu":            "user32.dll",
		"GetCursorPos":           "user32.dll",
		"SetForegroundWindow":    "user32.dll",
		"PostQuitMessage":        "user32.dll",
		"FillRect":               "user32.dll",
		"CreateIconIndirect":     "user32.dll",
		"DestroyIcon":            "user32.dll",
		// shell32.dll
		"Shell_NotifyIconW": "shell32.dll",
		"ShellExecuteW":     "shell32.dll",
		// gdi32.dll
		"Rectangle":          "gdi32.dll",
		"CreateDCW":          "gdi32.dll",
		"CreateCompatibleDC": "gdi32.dll",
		"DeleteDC":           "gdi32.dll",
		"SelectObject":       "gdi32.dll",
		"DeleteObject":       "gdi32.dll",
		"CreateSolidBrush":   "gdi32.dll",
		"Ellipse":            "gdi32.dll",
		"CreateDIBSection":   "gdi32.dll",
		"TextOutW":           "gdi32.dll",
		"SetTextColor":       "gdi32.dll",
		"SetBkMode":          "gdi32.dll",
	}

	got := make(map[string]string)
	for _, b := range procBindings() {
		got[b.name] = b.dll
	}

	for name, dll := range want {
		actual, ok := got[name]
		if !ok {
			t.Errorf("procedure %s is not declared by the tray package", name)
			continue
		}
		if actual != dll {
			t.Errorf("procedure %s declared in %s, want %s", name, actual, dll)
		}
	}

	for name := range got {
		if _, ok := want[name]; !ok {
			t.Errorf("procedure %s is declared but missing from the ownership table", name)
		}
	}
}

// TestResolveProcsSucceeds verifies the startup-path resolution helper
// returns no error, i.e. every tray procedure is callable.
func TestResolveProcsSucceeds(t *testing.T) {
	if err := resolveProcs(); err != nil {
		t.Fatalf("resolveProcs() = %v, want nil", err)
	}
}
