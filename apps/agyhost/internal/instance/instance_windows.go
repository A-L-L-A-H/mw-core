//go:build windows

package instance

import (
	"errors"
	"syscall"

	"golang.org/x/sys/windows"
)

// platformGuard is the operating-system specific half of the guard.
type platformGuard interface {
	release()
}

// platformAcquire claims the operating-system slot for name.
//
// On Windows the slot is a named mutex in the per-session "Local\" namespace.
// CreateMutex reports ERROR_ALREADY_EXISTS when the object is already present,
// but it still hands back a valid handle to it, so that handle is closed
// before returning: leaving it open would keep the mutex object alive and
// would leak the guard for the lifetime of the process.
//
// The mutex is created without taking initial ownership. It is used purely as
// a named, kernel-backed existence marker: the process holds the handle open
// for as long as it owns the slot, and the object disappears automatically
// when the last handle is closed, including when the process is killed. That
// is what makes a crashed instance recoverable without a stale-lock file.
func platformAcquire(name string) (platformGuard, error) {
	ptr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}

	handle, err := windows.CreateMutex(nil, false, ptr)
	if handle != 0 {
		if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			// The handle is a reference to the existing mutex. It must be
			// released, otherwise this process would keep the object alive
			// and would block every later launch.
			_ = windows.CloseHandle(handle)
			return nil, ErrAlreadyRunning
		}
		if err != nil {
			_ = windows.CloseHandle(handle)
			return nil, err
		}
		return &windowsMutex{handle: handle}, nil
	}
	if err == nil {
		err = syscall.EINVAL
	}
	return nil, err
}

// windowsMutex holds the handle to the named mutex that marks the slot as
// taken. Closing the handle destroys the mutex object once the last handle
// goes away, so no explicit cleanup is required on process exit.
type windowsMutex struct {
	handle windows.Handle
}

func (m *windowsMutex) release() {
	if m == nil || m.handle == 0 {
		return
	}
	_ = windows.CloseHandle(m.handle)
	m.handle = 0
}
