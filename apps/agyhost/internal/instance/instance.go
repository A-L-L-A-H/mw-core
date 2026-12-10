// Package instance provides a single-instance guard for the AGY Host tray.
//
// Launching agy-host.exe twice must not add a second notification-area icon or
// a second WebHost listener on the same port. The guard is backed by a named
// operating-system mutex on Windows, which is visible to every process in the
// same logon session, and by an in-process registry on every platform so the
// acquire/release semantics are identical - and therefore testable - on all
// operating systems.
//
// The guard is deliberately advisory: it prevents the duplicate launch, it
// does not authenticate the other process. A hostile process in the same
// session could pre-create the mutex to deny the tray a start; that is a
// local denial-of-service, not a privilege escalation, and it is the same
// trade-off every Windows single-instance application makes.
package instance

import (
	"errors"
	"sync"
)

// ErrAlreadyRunning reports that another instance already owns the guard.
var ErrAlreadyRunning = errors.New("an instance of AGY Host is already running")

// DefaultName is the fixed, stable name of the tray single-instance slot.
//
// The name is a constant on purpose: changing it would let a stale build and a
// new build run side by side, and it would silently split the guard between
// releases. The "Local\" prefix keeps the object in the per-session namespace,
// so two different users signed into the same machine never block each other
// and no elevation is required to create it.
const DefaultName = `Local\A-L-L-A-H.AGYHost.Tray`

// Guard is an acquired single-instance slot.
//
// Release must be called when the owning process is done; Release is
// idempotent, so it is safe to defer it and also call it explicitly.
type Guard struct {
	name     string
	platform platformGuard
	once     sync.Once
}

// registry tracks the slots held by this process. It closes the gap between
// "the operating system says the mutex exists" and "this process already owns
// it", and it gives non-Windows platforms the same observable behaviour.
var (
	registryMu sync.Mutex
	registry   = make(map[string]bool)
)

// Acquire claims the single-instance slot called name.
//
// It returns ErrAlreadyRunning when the slot is already owned, either by this
// process or by another process in the same session. Any other error means the
// slot could not be inspected and the caller must not assume it owns it.
//
// Passing an empty name claims DefaultName.
func Acquire(name string) (*Guard, error) {
	if name == "" {
		name = DefaultName
	}

	registryMu.Lock()
	if registry[name] {
		registryMu.Unlock()
		return nil, ErrAlreadyRunning
	}
	registry[name] = true
	registryMu.Unlock()

	platform, err := platformAcquire(name)
	if err != nil {
		registryMu.Lock()
		delete(registry, name)
		registryMu.Unlock()
		return nil, err
	}

	return &Guard{name: name, platform: platform}, nil
}

// Name returns the name of the acquired slot.
func (g *Guard) Name() string {
	if g == nil {
		return ""
	}
	return g.name
}

// Release gives the slot back. Calling it more than once is safe and does
// nothing after the first call.
func (g *Guard) Release() {
	if g == nil {
		return
	}
	g.once.Do(func() {
		registryMu.Lock()
		delete(registry, g.name)
		registryMu.Unlock()
		g.platform.release()
	})
}
