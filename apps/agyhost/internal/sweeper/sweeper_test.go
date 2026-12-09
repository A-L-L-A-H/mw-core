package sweeper

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestClassifyPathSafetyAndRiskTiers(t *testing.T) {
	cases := []struct {
		path     string
		wantCat  string
		wantSafe string
		wantTier string
	}{
		{`C:\Windows\System32`, "System / Protected", SafetyProtected, RiskR4},
		{"/etc/nginx", "System / Protected", SafetyProtected, RiskR4},
		{`C:\Users\dev\.gemini\antigravity\worktrees`, "Antigravity Worktrees", SafetyCaution, RiskR2},
		{`C:\Users\dev\AppData\Local\antigravity-updater`, "Updater Orphan", SafetySafe, RiskR1},
		{`C:\Users\dev\AppData\Local\Google\Chrome\User Data\Default\Cache`, "Browser Cache", SafetySafe, RiskR1},
		{`C:\Users\dev\AppData\Local\go-build`, "Go Build Cache", SafetySafe, RiskR1},
		{"/home/dev/.cargo/registry/cache/index", "Rust Package Cache", SafetySafe, RiskR1},
		{"/var/lib/docker/buildx/activity", "Docker Build Cache", SafetySafe, RiskR1},
		{"/home/dev/.rocksoul/worktrees/wt-1", "Rocksoul Worktrees", SafetyCaution, RiskR2},
	}
	for _, tc := range cases {
		cat, safe := ClassifyPath(tc.path)
		tier := RiskTierForSafety(safe)
		if cat != tc.wantCat || safe != tc.wantSafe || tier != tc.wantTier {
			t.Errorf("ClassifyPath(%q) = (%q, %q, %q), want (%q, %q, %q)",
				tc.path, cat, safe, tier, tc.wantCat, tc.wantSafe, tc.wantTier)
		}
	}
}

func TestProtectedPathBlocksR4Targets(t *testing.T) {
	if blocked, _ := ProtectedPath(""); !blocked {
		t.Error("expected empty path to be blocked")
	}
	if blocked, _ := ProtectedPath(`C:\`); !blocked {
		t.Error("expected drive root to be blocked")
	}
	if blocked, _ := ProtectedPath(`C:\Windows`); !blocked {
		t.Error("expected Windows dir to be blocked")
	}
	if blocked, _ := ProtectedPath("/repo/.git/objects"); !blocked {
		t.Error("expected .git dir to be blocked")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if blocked, _ := ProtectedPath(home); !blocked {
			t.Errorf("expected user home %q to be blocked", home)
		}
	}
}

func TestCleanSafetyTierConfirmationGating(t *testing.T) {
	root := t.TempDir()
	safeTarget := filepath.Join(root, "temp")
	cautionTarget := filepath.Join(root, "worktrees")
	for _, dir := range []string{filepath.Join(safeTarget, "nested"), filepath.Join(cautionTarget, "wt-1")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	safeFile := filepath.Join(safeTarget, "nested", "junk.txt")
	cautionFile := filepath.Join(cautionTarget, "wt-1", "notes.txt")
	if err := os.WriteFile(safeFile, []byte("1234567890"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cautionFile, []byte("abcdefghij"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Dry-run simulates without deleting files.
	dry, err := DryRunClean(context.Background(), []string{safeTarget})
	if err != nil {
		t.Fatal(err)
	}
	if !dry.DryRun || dry.Confirmed || dry.FreedBytes != 10 || dry.DeletedFiles != 1 {
		t.Fatalf("unexpected dry-run result: %+v", dry)
	}
	if _, err := os.Stat(safeFile); err != nil {
		t.Fatal("dry-run must never delete files")
	}

	// 2. Live clean without ExplicitConfirm fails closed and leaves files intact.
	if _, err := Clean(context.Background(), []string{safeTarget}, CleanOptions{DryRun: false}); !errors.Is(err, ErrConfirmationRequired) {
		t.Fatalf("expected ErrConfirmationRequired when ExplicitConfirm=false, got %v", err)
	}
	if _, err := os.Stat(safeFile); err != nil {
		t.Fatal("unconfirmed live clean must never delete files")
	}

	// 3. Live clean with ExplicitConfirm=true but empty token fails closed.
	if _, err := Clean(context.Background(), []string{safeTarget}, CleanOptions{
		DryRun:            false,
		ExplicitConfirm:   true,
		ConfirmationToken: "   ",
	}); !errors.Is(err, ErrConfirmationRequired) {
		t.Fatalf("expected ErrConfirmationRequired when token is blank, got %v", err)
	}
	if _, err := os.Stat(safeFile); err != nil {
		t.Fatal("blank-token live clean must never delete files")
	}

	// 4. Live clean with confirmation blocks R2 caution target unless AllowCaution=true,
	// and blocks R4 protected targets unconditionally.
	res, err := Clean(context.Background(), []string{cautionTarget, `C:\Windows`}, CleanOptions{
		DryRun:            false,
		ExplicitConfirm:   true,
		ConfirmationToken: "CONFIRM",
		AllowCaution:      false,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.DeletedFiles != 0 || len(res.Blocked) != 2 {
		t.Fatalf("expected both R2 caution and R4 protected to be blocked, got %+v", res)
	}
	if _, err := os.Stat(cautionFile); err != nil {
		t.Fatal("R2 caution file must not be deleted without AllowCaution")
	}

	// 5. Confirmed live clean on R1 safe target deletes contents while preserving dir.
	live, err := Clean(context.Background(), []string{safeTarget}, CleanOptions{
		DryRun:            false,
		ExplicitConfirm:   true,
		ConfirmationToken: "CONFIRM",
	})
	if err != nil {
		t.Fatal(err)
	}
	if live.FreedBytes != 10 || live.DeletedFiles != 1 || !live.Confirmed {
		t.Fatalf("unexpected live result: %+v", live)
	}
	if _, err := os.Stat(safeFile); !os.IsNotExist(err) {
		t.Fatalf("expected safe file deleted, got err=%v", err)
	}
	if _, err := os.Stat(safeTarget); err != nil {
		t.Fatalf("root target directory must be preserved: %v", err)
	}
}

func TestScanDirectoryReadOnlyAndAuditReport(t *testing.T) {
	root := t.TempDir()
	cacheDir := filepath.Join(root, "go-build")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cacheDir, "a.bin"), []byte("12345"), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := ScanDirectory(context.Background(), root, 2, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if rep.ScannedBytes != 5 || rep.ScannedFiles != 1 {
		t.Fatalf("unexpected scan totals: %+v", rep)
	}
	if len(rep.TopDirectories) != 1 || rep.TopDirectories[0].RiskTier != RiskR1 {
		t.Fatalf("unexpected top directories: %+v", rep.TopDirectories)
	}
	if _, err := os.Stat(filepath.Join(cacheDir, "a.bin")); err != nil {
		t.Fatal("ScanDirectory must never mutate files")
	}
}

func TestBuildEmpireSweepSummaryFiveDomains(t *testing.T) {
	home := t.TempDir()
	dirs := []string{
		filepath.Join(home, ".gemini", "antigravity", "worktrees"),
		filepath.Join(home, ".docker", "buildx"),
		filepath.Join(home, "AppData", "Local", "go-build"),
		filepath.Join(home, ".cargo", "registry", "cache"),
		filepath.Join(home, ".rocksoul", "worktrees"),
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "blob.bin"), []byte("0123456789"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	summary := BuildEmpireSweepSummary(home)
	if len(summary.Groups) != 5 {
		t.Fatalf("expected 5 Empire domains, got %d", len(summary.Groups))
	}
	if summary.TotalReclaimBytes < 50 || summary.SafeReclaimBytes < 30 {
		t.Fatalf("unexpected reclaim totals: %+v", summary)
	}
}

func TestEvaluateTrayWatchdogThresholdsAndOptIn(t *testing.T) {
	drives := []DriveInfo{
		{Drive: "C:", Total: 100 << 30, Free: 3 << 30, UsedPct: 97, Status: "critical"},
		{Drive: "D:", Total: 100 << 30, Free: 12 << 30, UsedPct: 88, Status: "warn"},
		{Drive: "Z:", Total: 100 << 30, Free: 60 << 30, UsedPct: 40, Status: "ok"},
	}

	cfg := DefaultTrayWatchdogConfig()
	alerts := EvaluateTrayWatchdog(drives, cfg)
	if len(alerts) != 3 {
		t.Fatalf("expected 3 alerts, got %d", len(alerts))
	}
	if alerts[0].Level != "critical" || !alerts[0].RequiresConfirmation || !alerts[0].RecommendEmpireSweep {
		t.Fatalf("unexpected critical alert: %+v", alerts[0])
	}
	if alerts[1].Level != "warn" || !alerts[1].RequiresConfirmation || !alerts[1].RecommendEmpireSweep {
		t.Fatalf("unexpected warn alert: %+v", alerts[1])
	}
	if alerts[2].Level != "ok" || alerts[2].RequiresConfirmation || alerts[2].RecommendEmpireSweep {
		t.Fatalf("unexpected ok alert: %+v", alerts[2])
	}

	cfg.AutoSweepOptIn = true
	optIn := EvaluateTrayWatchdog(drives, cfg)
	if optIn[0].RequiresConfirmation {
		t.Fatal("expected RequiresConfirmation=false when AutoSweepOptIn=true")
	}
}
