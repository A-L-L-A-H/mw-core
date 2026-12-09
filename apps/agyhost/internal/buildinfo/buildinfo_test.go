package buildinfo

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The release tooling injects these variables at build time via
//
//	-ldflags "-X github.com/A-L-L-A-H/mw-agyhost/internal/buildinfo.Version=... \
//	           -X github.com/A-L-L-A-H/mw-agyhost/internal/buildinfo.Commit=... \
//	           -X github.com/A-L-L-A-H/mw-agyhost/internal/buildinfo.BuildTime=..."
//
// (see .goreleaser.yaml and the windows-installer job in
// .github/workflows/release.yml). If any of these variables is renamed or
// removed, the -X flag silently no-ops and every shipped binary falls back to
// the sentinel defaults below, reporting a meaningless version. This test pins
// the contract so that drift fails at CI time instead of at release time.
func TestLdflagsTargetVariablesExist(t *testing.T) {
	if Version != "dev" {
		t.Errorf("Version sentinel default changed: got %q, want %q (renaming this variable breaks ldflags -X injection in release builds)", Version, "dev")
	}
	if Commit != "none" {
		t.Errorf("Commit sentinel default changed: got %q, want %q (renaming this variable breaks ldflags -X injection in release builds)", Commit, "none")
	}
	if BuildTime != "unknown" {
		t.Errorf("BuildTime sentinel default changed: got %q, want %q (renaming this variable breaks ldflags -X injection in release builds)", BuildTime, "unknown")
	}
}

func TestStringFormatsVersionCommitAndBuildTime(t *testing.T) {
	orig := struct{ v, c, b string }{Version, Commit, BuildTime}
	defer func() { Version, Commit, BuildTime = orig.v, orig.c, orig.b }()

	Version, Commit, BuildTime = "9.9.9", "deadbeef", "2026-01-02T03:04:05Z"
	want := "9.9.9 (commit deadbeef, built 2026-01-02T03:04:05Z)"
	if got := String(); got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

// TestVERSIONFileIsBareSemverAndMatchesManifest guards the single source of
// truth for the release version: the VERSION file must be a bare semver
// string and must agree with the release-please manifest, so goreleaser tags,
// the VERSION file and release builds can never drift apart.
func TestVERSIONFileIsBareSemverAndMatchesManifest(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "VERSION"))
	if err != nil {
		t.Fatalf("read VERSION: %v", err)
	}
	ver := strings.TrimSpace(string(raw))
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(ver) {
		t.Fatalf("VERSION file must contain bare semver (e.g. 1.3.0), got %q", ver)
	}

	manifestRaw, err := os.ReadFile(filepath.Join("..", "..", ".release-please-manifest.json"))
	if err != nil {
		t.Fatalf("read .release-please-manifest.json: %v", err)
	}
	m := regexp.MustCompile(`"\."\s*:\s*"(\d+\.\d+\.\d+)"`).FindStringSubmatch(string(manifestRaw))
	if m == nil {
		t.Fatalf("could not find root package version in .release-please-manifest.json: %s", manifestRaw)
	}
	if m[1] != ver {
		t.Errorf("version drift: VERSION=%q but .release-please-manifest.json says %q; release-please keeps them in sync, so this means one was edited without the other", ver, m[1])
	}
}
