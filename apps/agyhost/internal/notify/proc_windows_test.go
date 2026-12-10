//go:build windows

package notify

import (
	"testing"

	"golang.org/x/sys/windows"
)

// TestNotifyProcsResolveInDeclaredDLL guards against the class of startup
// panic where a Win32 entry point is looked up in the wrong DLL: a
// LazyProc.Call runs mustFind and panics the whole process when the
// procedure is missing from the module it was bound to.
//
// The table below is the DECLARED binding of every proc in the package; the
// test walks the real package variables so a proc that was moved to the
// wrong DLL fails here instead of at runtime.
func TestNotifyProcsResolveInDeclaredDLL(t *testing.T) {
	bindings := procBindings()
	if len(bindings) == 0 {
		t.Fatal("no proc bindings declared")
	}
	for _, b := range bindings {
		if b.proc == nil {
			t.Errorf("%s!%s is not bound", b.dll, b.name)
			continue
		}
		if err := b.proc.Find(); err != nil {
			t.Errorf("%s!%s does not resolve: %v", b.dll, b.name, err)
		}
	}
}

// TestNotifyProcBindingsMatchRealDLLs is the non-vacuity proof: every
// declared binding must also resolve in the DLL the package claims.
func TestNotifyProcBindingsMatchRealDLLs(t *testing.T) {
	for _, b := range procBindings() {
		p := windows.NewLazySystemDLL(b.dll).NewProc(b.name)
		if err := p.Find(); err != nil {
			t.Errorf("%s!%s does not resolve in its declared DLL: %v", b.dll, b.name, err)
		}
	}
}
