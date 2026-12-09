package instance

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

// uniqueName returns a slot name that no other test in this process uses, so
// the tests stay independent of each other and of a real running instance.
func uniqueName(t *testing.T) string {
	t.Helper()
	return `Local\A-L-L-A-H.AGYHost.Test.` + filepath.Base(t.TempDir())
}

// TestAcquireSecondReportsAlreadyRunning is the core guard test.
//
// It is deliberately non-vacuous: with the guard deleted, the second Acquire
// would succeed and this test would fail, because it asserts that the second
// Acquire is refused while the first slot is still held.
func TestAcquireSecondReportsAlreadyRunning(t *testing.T) {
	name := uniqueName(t)

	first, err := Acquire(name)
	if err != nil {
		t.Fatalf("first Acquire failed: %v", err)
	}
	if first == nil {
		t.Fatal("first Acquire returned a nil guard")
	}
	t.Cleanup(first.Release)

	second, err := Acquire(name)
	if err == nil {
		second.Release()
		t.Fatal("second Acquire must be refused while the first instance holds the slot")
	}
	if !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("expected ErrAlreadyRunning, got %v", err)
	}
	if second != nil {
		t.Fatal("a refused Acquire must not return a guard")
	}
}

// TestReleaseAllowsLaterAcquire proves the slot is actually given back, not
// merely marked busy forever.
func TestReleaseAllowsLaterAcquire(t *testing.T) {
	name := uniqueName(t)

	first, err := Acquire(name)
	if err != nil {
		t.Fatalf("first Acquire failed: %v", err)
	}

	first.Release()

	second, err := Acquire(name)
	if err != nil {
		t.Fatalf("Acquire after Release must succeed, got %v", err)
	}
	second.Release()
}

// TestReleaseIsIdempotent proves a double Release neither panics nor steals
// the slot from the next owner.
func TestReleaseIsIdempotent(t *testing.T) {
	name := uniqueName(t)

	guard, err := Acquire(name)
	if err != nil {
		t.Fatalf("Acquire failed: %v", err)
	}

	guard.Release()
	guard.Release()
	guard.Release()

	again, err := Acquire(name)
	if err != nil {
		t.Fatalf("Acquire after repeated Release must succeed, got %v", err)
	}
	again.Release()
}

// TestDefaultNameIsStableAndSessionScoped pins the contract of the slot name.
//
// A changing name would let a stale build and a new build run side by side,
// and a "Global\" name would let one user block another user's tray on the
// same machine.
func TestDefaultNameIsStableAndSessionScoped(t *testing.T) {
	if DefaultName != `Local\A-L-L-A-H.AGYHost.Tray` {
		t.Fatalf("DefaultName must stay stable, got %q", DefaultName)
	}
	if !strings.HasPrefix(DefaultName, `Local\`) {
		t.Fatalf("DefaultName must be session scoped, got %q", DefaultName)
	}
	if strings.HasPrefix(DefaultName, `Global\`) {
		t.Fatalf("DefaultName must not require elevation, got %q", DefaultName)
	}
}

// TestAcquireEmptyNameUsesDefault proves the empty-name convenience path
// resolves to the default slot.
func TestAcquireEmptyNameUsesDefault(t *testing.T) {
	guard, err := Acquire("")
	if err != nil {
		t.Fatalf("Acquire(\"\") failed: %v", err)
	}
	t.Cleanup(guard.Release)

	if guard.Name() != DefaultName {
		t.Fatalf("expected default name %q, got %q", DefaultName, guard.Name())
	}
}

// TestAcquireDefaultTwiceIsRefused exercises the real production slot name.
func TestAcquireDefaultTwiceIsRefused(t *testing.T) {
	first, err := Acquire(DefaultName)
	if err != nil {
		t.Fatalf("Acquire(DefaultName) failed: %v", err)
	}
	t.Cleanup(first.Release)

	if _, err := Acquire(DefaultName); !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("expected ErrAlreadyRunning for the default slot, got %v", err)
	}
}

// TestConcurrentAcquireElectsExactlyOneWinner proves the guard is race-free:
// however many goroutines race for the same slot, exactly one may hold it.
//
// Every racer blocks until all of them have reached the Acquire call, so the
// winner is decided by the guard rather than by scheduling luck. The winner
// holds the slot until every other racer has finished its attempt, so a loser
// can never be turned into a second winner by the first one releasing early.
func TestConcurrentAcquireElectsExactlyOneWinner(t *testing.T) {
	name := uniqueName(t)

	const racers = 16
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		winners int
	)
	ready := sync.WaitGroup{}
	ready.Add(racers)
	attempted := sync.WaitGroup{}
	attempted.Add(racers)
	allAttempted := make(chan struct{})
	start := make(chan struct{})

	go func() {
		attempted.Wait()
		close(allAttempted)
	}()

	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ready.Done()
			<-start
			guard, err := Acquire(name)
			// Signal that this racer has finished its attempt regardless of
			// the outcome, so the winner knows when it may release.
			attempted.Done()
			if err != nil {
				if !errors.Is(err, ErrAlreadyRunning) {
					t.Errorf("unexpected error: %v", err)
				}
				return
			}
			mu.Lock()
			winners++
			mu.Unlock()
			<-allAttempted
			guard.Release()
		}()
	}
	ready.Wait()
	close(start)
	wg.Wait()

	if winners != 1 {
		t.Fatalf("expected exactly one winner, got %d", winners)
	}
}

// TestNilGuardReleaseIsSafe proves a nil guard cannot panic, which matters
// because main() defers Release on a value that may be nil on an early exit.
func TestNilGuardReleaseIsSafe(t *testing.T) {
	var guard *Guard
	guard.Release()
	if guard.Name() != "" {
		t.Fatal("a nil guard must report an empty name")
	}
}

// TestSlotReleasedWhenProcessExitsWithoutRelease documents the crash-recovery
// property of the Windows implementation: the named mutex object is destroyed
// by the kernel when the last handle goes away, so a killed instance does not
// leave a stale lock behind.
//
// A helper process acquires a unique slot and exits without releasing it. The
// parent then must be able to acquire the SAME slot, which is only possible if
// the kernel reclaimed the object. On non-Windows the platform backend is a
// documented no-op, so this cross-process property is meaningless and skipped.
func TestSlotReleasedWhenProcessExitsWithoutRelease(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("cross-process named mutex recovery is Windows-only")
	}

	const helperEnv = "AGYHOST_INSTANCE_CRASH_HELPER"
	name := uniqueName(t)

	if os.Getenv(helperEnv) == name {
		guard, err := Acquire(name)
		if err != nil {
			fmt.Fprintf(os.Stderr, "helper Acquire failed: %v\n", err)
			os.Exit(4)
		}
		// Exit without calling Release: simulate a crash. The OS will close
		// the helper's handle, so we must keep this value alive until exit.
		runtime.KeepAlive(guard)
		os.Exit(0)
	}

	cmd := exec.Command(os.Args[0], "-test.run=TestSlotReleasedWhenProcessExitsWithoutRelease")
	cmd.Env = append(os.Environ(), helperEnv+"="+name)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("helper process failed: %v (%s)", err, out)
	}

	// If the OS did not reclaim the helper's named mutex, this Acquire would
	// fail with ErrAlreadyRunning.
	guard, err := Acquire(name)
	if err != nil {
		t.Fatalf("slot must be reclaimable after helper process exits without Release: %v (%s)", err, out)
	}
	guard.Release()
}

// TestSecondProcessIsRefused proves the guard works across process
// boundaries, which is the property that actually stops a duplicate tray
// icon. The in-process registry alone cannot prove it, because a second
// agy-host.exe is a different process.
//
// A helper process tries to acquire the slot the parent is holding and must
// be told that an instance is already running. After the parent releases, the
// same helper must succeed, which also proves the slot was really given back
// rather than merely reported as busy.
func TestSecondProcessIsRefused(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("cross-process named mutex guard is Windows-only")
	}
	const helperEnv = "AGYHOST_INSTANCE_XPROC_HELPER"
	name := `Local\A-L-L-A-H.AGYHost.XProc`

	if os.Getenv(helperEnv) == name {
		guard, err := Acquire(name)
		if err != nil {
			if errors.Is(err, ErrAlreadyRunning) {
				// Refused, as expected while the parent holds the slot.
				os.Exit(3)
			}
			os.Exit(4)
		}
		guard.Release()
		os.Exit(0)
	}

	guard, err := Acquire(name)
	if err != nil {
		t.Fatalf("parent Acquire failed: %v", err)
	}

	cmd := exec.Command(os.Args[0], "-test.run=TestSecondProcessIsRefused")
	cmd.Env = append(os.Environ(), helperEnv+"="+name)
	out, err := cmd.CombinedOutput()
	code := cmd.ProcessState.ExitCode()
	if code != 3 {
		t.Fatalf("a second process must be refused with the already-running answer; exit=%d err=%v out=%s", code, err, out)
	}
	if err == nil {
		t.Fatal("a refused second process must report a non-zero exit")
	}

	guard.Release()

	cmd = exec.Command(os.Args[0], "-test.run=TestSecondProcessIsRefused")
	cmd.Env = append(os.Environ(), helperEnv+"="+name)
	out, err = cmd.CombinedOutput()
	code = cmd.ProcessState.ExitCode()
	if code != 0 {
		t.Fatalf("the slot must be free after release; helper exit=%d err=%v out=%s", code, err, out)
	}
}
