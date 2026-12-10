//go:build windows

package discovery

import (
	"encoding/binary"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

func getProcessInfo(port int) (int, string, string) {
	return getProcessInfoWindows(port)
}

func verifyAuthenticode(path string) bool {
	return verifyAuthenticodeWindows(path)
}

func getProcessInfoWindows(port int) (int, string, string) {
	pid := findPIDByPort(port)
	if pid == 0 {
		return 0, "", ""
	}

	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return pid, "", ""
	}
	defer windows.CloseHandle(handle)

	creationTime, ok := getProcessCreationTime(handle)
	if !ok || !processIdentityStillMatches(pid, creationTime) {
		return 0, "", ""
	}

	// Re-read the table after opening the process.  PID reuse or a table/process
	// race must invalidate the association rather than allowing an unrelated
	// executable to be considered verified.
	if findPIDByPort(port) != pid {
		return 0, "", ""
	}

	exePath := getProcessExePathFromHandle(handle)
	if exePath == "" {
		return pid, "", ""
	}

	owner := getProcessOwnerFromHandle(handle)
	if owner == "" {
		return pid, "", ""
	}

	if !processIdentityStillMatches(pid, creationTime) {
		return 0, "", ""
	}
	if findPIDByPort(port) != pid {
		return 0, "", ""
	}

	return pid, exePath, owner
}

// findPIDByPort returns a PID only when there is exactly one listening TCP/IPv4
// row for port on loopback or the wildcard address.  External-interface rows
// and ambiguous reused-port rows are deliberately ignored.
func findPIDByPort(port int) int {
	if port < 1 || port > 65535 {
		return 0
	}

	var size uint32
	ret, _, _ := procGetExtendedTcpTable.Call(
		0,
		uintptr(unsafe.Pointer(&size)),
		1,
		uintptr(AF_INET),
		uintptr(TCP_TABLE_OWNER_PID_LISTENER),
		0,
	)
	if ret != uintptr(windows.ERROR_INSUFFICIENT_BUFFER) {
		return 0
	}

	buf := make([]byte, size)
	ret, _, _ = procGetExtendedTcpTable.Call(
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
		1,
		uintptr(AF_INET),
		uintptr(TCP_TABLE_OWNER_PID_LISTENER),
		0,
	)
	if ret != 0 || len(buf) < 4 {
		return 0
	}

	numEntries := binary.LittleEndian.Uint32(buf[:4])
	const rowSize = 24
	if numEntries > uint32((len(buf)-4)/rowSize) {
		return 0
	}

	var matchPID uint32
	matches := 0
	for i := uint32(0); i < numEntries; i++ {
		offset := 4 + int(i)*rowSize
		row := buf[offset : offset+rowSize]

		localPort := tcpPortFromOwnerPIDRow(row)
		if localPort != port {
			continue
		}
		if !isLoopbackOrWildcardAddress(row[4:8]) {
			continue
		}

		pid := binary.LittleEndian.Uint32(row[20:24])
		if pid == 0 {
			continue
		}
		if matches == 0 {
			matchPID = pid
		} else if matchPID != pid {
			return 0
		}
		matches++
	}

	if matches == 0 || matches != 1 {
		return 0
	}
	return int(matchPID)
}

// TCP/IP APIs expose an address as a DWORD.  Depending on whether a caller
// constructed or normalized the row, the bytes can appear in host or network
// order.  Recognize both common representations so loopback/wildcard filtering
// remains strict.
func isLoopbackOrWildcardAddress(addr []byte) bool {
	if len(addr) != 4 {
		return false
	}

	allZero := addr[0] == 0 && addr[1] == 0 && addr[2] == 0 && addr[3] == 0
	if allZero {
		return true
	}

	// Network-order 127.x.x.x.
	if addr[0] == 127 && addr[1] == 0 && addr[2] == 0 {
		return true
	}
	// The same DWORD viewed with the IPv4 bytes in little-endian host order.
	if addr[3] == 127 && addr[1] == 0 && addr[2] == 0 {
		return true
	}

	return false
}

func tcpPortFromOwnerPIDRow(row []byte) int {
	if len(row) < 12 {
		return 0
	}
	// dwLocalPort is a DWORD containing the port in network byte order.
	// On little-endian Windows the low 16 bits hold the network-order bytes;
	// convert by swapping that 16-bit value to host byte order.
	raw := binary.LittleEndian.Uint32(row[8:12])
	port := swapUint16(uint16(raw & 0xffff))
	// port is uint16, range 0-65535 is guaranteed by type; check only for 0
	if port == 0 {
		return 0
	}
	return int(port)
}

func swapUint16(v uint16) uint16 {
	return (v << 8) | (v >> 8)
}

// getProcessExePathFromHandle is the canonical path resolver; getProcessExePath
// is kept for potential external callers and tests.
func getProcessExePath(pid int) string {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return ""
	}
	_ = windows.CloseHandle(handle) // best effort
	creationTime, ok := getProcessCreationTime(handle)
	if !ok || !processIdentityStillMatches(pid, creationTime) {
		return ""
	}
	return getProcessExePathFromHandle(handle)
}

func getProcessExePathFromHandle(handle windows.Handle) string {
	var buf [32768]uint16
	length := uint32(len(buf))
	ret, _, _ := procQueryFullProcessImageNameW.Call(
		uintptr(handle),
		0,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&length)),
	)
	if ret != 0 && length > 0 && length <= uint32(len(buf)) {
		path := windows.UTF16ToString(buf[:length])
		if path != "" {
			return convertDevicePathToDOS(path)
		}
	}

	var psapiBuf [32768]uint16
	moduleLength, _, _ := procGetModuleFileNameExW.Call(
		uintptr(handle),
		0,
		uintptr(unsafe.Pointer(&psapiBuf[0])),
		uintptr(len(psapiBuf)),
	)
	if moduleLength == 0 {
		return ""
	}
	path := windows.UTF16ToString(psapiBuf[:moduleLength])
	if path == "" {
		return ""
	}
	return convertDevicePathToDOS(path)
}

func getProcessOwner(pid int) string {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return ""
	}
	_ = windows.CloseHandle(handle) // best effort
	creationTime, ok := getProcessCreationTime(handle)
	if !ok || !processIdentityStillMatches(pid, creationTime) {
		return ""
	}
	return getProcessOwnerFromHandle(handle)
}

func getProcessOwnerFromHandle(handle windows.Handle) string {
	var token windows.Token
	if err := windows.OpenProcessToken(handle, windows.TOKEN_QUERY, &token); err != nil {
		return ""
	}
	defer token.Close()

	user, err := token.GetTokenUser()
	if err != nil || user == nil || user.User.Sid == nil {
		return ""
	}

	sid := user.User.Sid
	account, domain, _, err := sid.LookupAccount("")
	if err != nil || account == "" {
		return ""
	}
	if domain != "" {
		return domain + "\\" + account
	}
	return account
}

type windowsFileTime struct {
	LowDateTime  uint32
	HighDateTime uint32
}

func getProcessCreationTime(handle windows.Handle) (uint64, bool) {
	var creation, exit, kernel, user windowsFileTime
	ret, _, _ := procGetProcessTimes.Call(
		uintptr(handle),
		uintptr(unsafe.Pointer(&creation)),
		uintptr(unsafe.Pointer(&exit)),
		uintptr(unsafe.Pointer(&kernel)),
		uintptr(unsafe.Pointer(&user)),
	)
	if ret == 0 {
		return 0, false
	}
	creationTime := uint64(creation.HighDateTime)<<32 | uint64(creation.LowDateTime)
	return creationTime, creationTime != 0
}

func processIdentityStillMatches(pid int, creationTime uint64) bool {
	if pid <= 0 || creationTime == 0 {
		return false
	}
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(handle)

	currentCreationTime, ok := getProcessCreationTime(handle)
	return ok && currentCreationTime == creationTime
}

func verifyAuthenticodeWindows(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}

	type winTrustFileInfo struct {
		Size         uint32
		FilePath     *uint16
		FileHandle   windows.Handle
		KnownSubject *windows.GUID
	}

	type winTrustData struct {
		Size              uint32
		PolicyCallback    uintptr
		SIPCallback       uintptr
		UIChoice          uint32
		RevocationChecks  uint32
		UnionChoice       uint32
		UnionFile         uintptr
		StateAction       uint32
		StateData         windows.Handle
		URLReference      *uint16
		ProvFlags         uint32
		UIContext         uint32
		SignatureSettings uintptr
	}

	const (
		WTD_UI_NONE                  = 2
		WTD_REVOKE_NONE              = 0
		WTD_CHOICE_FILE              = 1
		WTD_STATEACTION_VERIFY       = 1
		WTD_STATEACTION_CLOSE        = 2
		WTD_CACHE_ONLY_URL_RETRIEVAL = 0x00000001
	)

	var actionID windows.GUID
	actionID, err = windows.GUIDFromString("{00AAC56B-CD44-11d0-8CC2-00C04FC295EE}")
	if err != nil {
		return false
	}

	pathPtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false
	}

	fileInfo := winTrustFileInfo{
		Size:     uint32(unsafe.Sizeof(winTrustFileInfo{})),
		FilePath: pathPtr,
	}
	trustData := winTrustData{
		Size:             uint32(unsafe.Sizeof(winTrustData{})),
		UIChoice:         WTD_UI_NONE,
		RevocationChecks: WTD_REVOKE_NONE,
		UnionChoice:      WTD_CHOICE_FILE,
		UnionFile:        uintptr(unsafe.Pointer(&fileInfo)),
		StateAction:      WTD_STATEACTION_VERIFY,
		ProvFlags:        WTD_CACHE_ONLY_URL_RETRIEVAL,
	}

	wintrust := windows.NewLazySystemDLL("wintrust.dll")
	verifyTrust := wintrust.NewProc("WinVerifyTrust")
	ret, _, _ := verifyTrust.Call(
		0,
		uintptr(unsafe.Pointer(&actionID)),
		uintptr(unsafe.Pointer(&trustData)),
	)

	trustData.StateAction = WTD_STATEACTION_CLOSE
	_, _, _ = verifyTrust.Call(
		0,
		uintptr(unsafe.Pointer(&actionID)),
		uintptr(unsafe.Pointer(&trustData)),
	)

	return ret == 0
}

func convertDevicePathToDOS(devicePath string) string {
	if len(devicePath) < 2 || devicePath[1] != ':' {
		buf, ok := getLogicalDriveStringsUTF16()
		if !ok {
			return devicePath
		}
		for _, drive := range buf {
			if len(drive) < 2 {
				continue
			}
			driveLetter := drive[:2]
			var targetBuf [windows.MAX_PATH]uint16
			drivePtr, err := windows.UTF16PtrFromString(driveLetter)
			if err != nil {
				continue
			}
			ret, _, _ := procQueryDosDevice.Call(
				uintptr(unsafe.Pointer(drivePtr)),
				uintptr(unsafe.Pointer(&targetBuf[0])),
				uintptr(len(targetBuf)),
			)
			if ret == 0 {
				continue
			}
			devicePrefix := windows.UTF16ToString(targetBuf[:])
			if devicePrefix != "" && len(devicePath) >= len(devicePrefix) && equalFold(devicePath[:len(devicePrefix)], devicePrefix) {
				return driveLetter + devicePath[len(devicePrefix):]
			}
		}
	}
	return devicePath
}

// getLogicalDriveStringsUTF16 performs the dynamic native two-pass call and
// parses the returned UTF-16 multi-string instead of passing a truncated
// UTF16ToString result to the drive loop.
func getLogicalDriveStringsUTF16() ([]string, bool) {
	buf := make([]uint16, 256)
	for {
		n, err := windows.GetLogicalDriveStrings(uint32(len(buf)), &buf[0])
		if err == nil && n > 0 && n < uint32(len(buf)) {
			return splitUTF16MultiString(buf[:n]), true
		}
		if len(buf) >= 32768 {
			return nil, false
		}
		buf = make([]uint16, len(buf)*2)
	}
}

func splitUTF16MultiString(buf []uint16) []string {
	var result []string
	start := 0
	for i, value := range buf {
		if value == 0 {
			if i > start {
				result = append(result, windows.UTF16ToString(buf[start:i]))
			}
			start = i + 1
		}
	}
	if start < len(buf) {
		result = append(result, windows.UTF16ToString(buf[start:]))
	}
	return result
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca := a[i]
		cb := b[i]
		if ca >= 'A' && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}

const (
	AF_INET                      = 2
	TCP_TABLE_OWNER_PID_LISTENER = 3
)

var (
	procGetExtendedTcpTable        = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")
	procQueryFullProcessImageNameW = windows.NewLazySystemDLL("kernel32.dll").NewProc("QueryFullProcessImageNameW")
	procGetModuleFileNameExW       = windows.NewLazySystemDLL("psapi.dll").NewProc("GetModuleFileNameExW")
	procGetProcessTimes            = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetProcessTimes")
	procQueryDosDevice             = windows.NewLazySystemDLL("kernel32.dll").NewProc("QueryDosDeviceW")
)
