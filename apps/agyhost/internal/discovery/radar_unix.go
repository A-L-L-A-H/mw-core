//go:build !windows

package discovery

func getProcessInfoUnix(port int) (int, string, string) {
	return 0, "", ""
}

func verifyAuthenticodeUnix(path string) bool {
	return false
}
