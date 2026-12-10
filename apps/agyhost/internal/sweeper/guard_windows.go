//go:build windows

package sweeper

import (
	"path/filepath"
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// runningProcesses enumerates live processes via Win32 Toolhelp32Snapshot without spawning a shell.
func runningProcesses() ([]runningProc, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = windows.CloseHandle(snap) }()

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := windows.Process32First(snap, &entry); err != nil {
		return nil, err
	}

	procs := make([]runningProc, 0, 128)
	for {
		exe := windows.UTF16ToString(entry.ExeFile[:])
		name := strings.TrimSuffix(exe, filepath.Ext(exe))
		if name != "" {
			procs = append(procs, runningProc{
				Name: name,
				PID:  strconv.FormatUint(uint64(entry.ProcessID), 10),
			})
		}
		if err := windows.Process32Next(snap, &entry); err != nil {
			break
		}
	}
	return procs, nil
}
