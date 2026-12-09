//go:build !windows

package discovery

// getProcessInfo returns no process metadata on non-Windows hosts. This keeps
// the shared radar code cross-compilable while Windows-only ownership and
// Authenticode checks stay in radar_windows.go.
func getProcessInfo(_ int) (int, string, string) {
	return 0, "", ""
}

// verifyAuthenticode is unavailable on non-Windows hosts. Fail closed by
// treating every binary as unverified.
func verifyAuthenticode(_ string) bool {
	return false
}
