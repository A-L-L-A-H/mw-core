package config

import (
	"fmt"
	"os"
	"path/filepath"
)

func Migrate() error {
	base, err := BaseDir()
	if err != nil {
		return err
	}
	for _, sub := range []string{"config", "state", "reports", "audit", "quarantine", "logs"} {
		if err := os.MkdirAll(filepath.Join(base, sub), 0o700); err != nil {
			return fmt.Errorf("create %s: %w", sub, err)
		}
	}
	return nil
}
