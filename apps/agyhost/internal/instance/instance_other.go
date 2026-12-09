//go:build !windows

package instance

// platformGuard is the operating-system specific half of the guard.
type platformGuard interface {
	release()
}

// platformAcquire claims the operating-system slot for name.
//
// On non-Windows platforms there is no cross-process primitive available
// without adding a dependency, so the slot is per-process only. The Windows
// build uses a named mutex, which is the platform AGY Host actually ships on.
func platformAcquire(name string) (platformGuard, error) {
	return noopGuard{}, nil
}

type noopGuard struct{}

func (noopGuard) release() {}
