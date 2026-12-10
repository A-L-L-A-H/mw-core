package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

var ErrUnsafePlan = errors.New("unsafe dry-run plan")

type Plan struct {
	Action string   `json:"action"`
	Paths  []string `json:"paths"`
}

func ValidateQuarantinePlan(plan Plan, dataDir string) error {
	if len(plan.Paths) == 0 {
		return ErrUnsafePlan
	}
	for _, p := range plan.Paths {
		if strings.ContainsAny(p, "*?") {
			return ErrUnsafePlan
		}
		if strings.Contains(strings.ToLower(p), "onedrive") ||
			strings.Contains(strings.ToLower(p), "dropbox") ||
			strings.Contains(strings.ToLower(p), "google drive") {
			return ErrUnsafePlan
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			return ErrUnsafePlan
		}
		info, err := os.Lstat(abs)
		if err != nil {
			return ErrUnsafePlan
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return ErrUnsafePlan
		}
		if info.IsDir() {
			base := filepath.Base(abs)
			if strings.HasPrefix(base, "agy-host-") && strings.HasPrefix(abs, dataDir) {
				continue
			}
			return ErrUnsafePlan
		}
	}
	return nil
}
