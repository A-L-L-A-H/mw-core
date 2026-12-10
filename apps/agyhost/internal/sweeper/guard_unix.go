//go:build !windows

package sweeper

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// runningProcesses reads /proc/<pid>/comm directly without spawning a shell.
func runningProcesses() ([]runningProc, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	procs := make([]runningProc, 0, 128)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		comm, err := os.ReadFile(filepath.Join("/proc", e.Name(), "comm"))
		if err != nil {
			continue
		}
		name := strings.TrimSpace(string(comm))
		if name != "" {
			procs = append(procs, runningProc{Name: name, PID: e.Name()})
		}
	}
	return procs, nil
}
