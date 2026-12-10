//go:build adversarial

package adversarial_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/A-L-L-A-H/mw-agyhost/internal/config"
	"github.com/A-L-L-A-H/mw-agyhost/internal/store"
)

func TestConfigMigrationIsIdempotent(t *testing.T) {
	if err := config.Migrate(); err != nil {
		t.Fatal(err)
	}
	if err := config.Migrate(); err != nil {
		t.Fatal(err)
	}
}

func TestDryRunRejectsUnsafePlans(t *testing.T) {
	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "state")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	cases := []store.Plan{
		{Action: "quarantine", Paths: []string{filepath.Join(tmp, "*.txt")}},
		{Action: "quarantine", Paths: []string{filepath.Join(tmp, "OneDrive", "x.txt")}},
		{Action: "quarantine", Paths: []string{tmp}},
	}
	for _, tc := range cases {
		if err := store.ValidateQuarantinePlan(tc, dataDir); err == nil {
			t.Fatalf("expected unsafe plan rejection: %v", tc.Paths)
		}
	}
	safeDir := filepath.Join(dataDir, "agy-host-quarantine-2026-01-01")
	if err := os.MkdirAll(safeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := store.ValidateQuarantinePlan(store.Plan{Action: "quarantine", Paths: []string{safeDir}}, dataDir); err != nil {
		t.Fatalf("expected safe plan acceptance: %v", err)
	}
	_ = strings.TrimSpace
}
