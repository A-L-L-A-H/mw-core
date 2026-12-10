package sweeper

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// RiskTierForSafety maps a sweeper safety label to its canonical R0-R4 tier.
func RiskTierForSafety(safety string) string {
	switch safety {
	case SafetySafe:
		return RiskR1
	case SafetyCaution:
		return RiskR2
	case SafetyProtected:
		return RiskR4
	default:
		return RiskR2
	}
}

// ClassifyPath maps a filesystem path to its category and R0-R4 safety tier.
func ClassifyPath(target string) (string, string) {
	cleaned := filepath.Clean(target)
	norm := strings.ToLower(strings.ReplaceAll(filepath.ToSlash(cleaned), "\\", "/"))
	parts := strings.Split(strings.TrimRight(norm, "/"), "/")
	base := parts[len(parts)-1]

	for _, seg := range []string{"windows", "program files", "program files (x86)", "programdata", "mw-echo-data"} {
		if hasSegment(norm, seg) {
			return "System / Protected", SafetyProtected
		}
	}
	for _, prefix := range []string{"/etc", "/usr", "/bin", "/sbin", "/boot", "/lib", "/proc", "/sys", "/dev"} {
		if norm == prefix || strings.HasPrefix(norm, prefix+"/") {
			return "System / Protected", SafetyProtected
		}
	}
	if hasSegment(norm, "$recycle.bin") || hasSegment(norm, "system volume information") {
		return "System / Protected", SafetyProtected
	}

	if strings.Contains(norm, ".gemini/antigravity/worktrees") {
		return "Antigravity Worktrees", SafetyCaution
	}
	if strings.Contains(norm, ".gemini/antigravity/brain") || strings.Contains(norm, ".gemini/antigravity/conversations") {
		return "Antigravity Memory", SafetyCaution
	}
	if strings.Contains(norm, ".rocksoul/worktrees") || hasSegment(norm, "rocksoul-sandbox") {
		return "Rocksoul Worktrees", SafetyCaution
	}
	if base == "worktrees" || hasSegment(norm, "worktrees") {
		return "AI Agent Worktrees", SafetyCaution
	}
	if strings.Contains(norm, "-updater") && strings.Contains(norm, "/appdata/local/") {
		return "Updater Orphan", SafetySafe
	}
	if hasSegment(norm, "ms-playwright") || hasSegment(norm, "ms-playwright-mcp") {
		return "Playwright Browsers", SafetyCaution
	}
	if hasSegment(norm, "node_modules") {
		return "Node Dependencies", SafetyCaution
	}
	if base == "target" && isRustTarget(cleaned) {
		return "Rust Build Artifacts", SafetySafe
	}
	if strings.Contains(norm, ".cargo/registry/cache") {
		return "Rust Package Cache", SafetySafe
	}
	if strings.Contains(norm, "docker/buildx") || hasSegment(norm, "buildkit") {
		return "Docker Build Cache", SafetySafe
	}
	switch base {
	case ".next", ".turbo", ".vite", "dist", "build":
		return "Frontend Build Cache", SafetySafe
	case "temp", "tmp":
		return "Temp Files", SafetySafe
	}
	if strings.Contains(norm, "npm-cache") || strings.Contains(norm, ".pnpm-store") ||
		strings.Contains(norm, ".bun/install/cache") || strings.Contains(norm, ".yarn/cache") {
		return "JS Package Cache", SafetySafe
	}
	if strings.Contains(norm, "go-build") || strings.Contains(norm, "go/pkg/mod/cache") {
		return "Go Build Cache", SafetySafe
	}
	if strings.Contains(norm, "pip/cache") || strings.Contains(norm, ".cache/uv") || strings.Contains(norm, ".cache/huggingface") {
		return "Python / ML Cache", SafetyCaution
	}
	if (strings.Contains(norm, "chrome/user data") || strings.Contains(norm, "edge/user data")) &&
		hasSegment(norm, "cache") {
		return "Browser Cache", SafetySafe
	}
	return "General Files", SafetyCaution
}

func isRustTarget(cleaned string) bool {
	parent := filepath.Dir(cleaned)
	if _, err := os.Stat(filepath.Join(parent, "Cargo.toml")); err == nil {
		return true
	}
	low := strings.ToLower(filepath.ToSlash(cleaned))
	return strings.Contains(low, "src-tauri") || strings.Contains(low, "rust")
}

func hasSegment(path, seg string) bool {
	for _, part := range strings.Split(path, "/") {
		if part == seg {
			return true
		}
	}
	return false
}

// ProtectedPath reports whether target falls under R4 protection and must never be cleaned.
func ProtectedPath(target string) (bool, string) {
	trimmed := strings.TrimSpace(target)
	if trimmed == "" {
		return true, "empty path"
	}
	if len(trimmed) >= 2 && trimmed[1] == ':' && ((trimmed[0] >= 'A' && trimmed[0] <= 'Z') || (trimmed[0] >= 'a' && trimmed[0] <= 'z')) {
		rest := strings.ReplaceAll(trimmed[2:], "\\", "/")
		if rest == "" || rest == "/" {
			return true, "drive root is protected"
		}
	}
	cleaned, err := filepath.Abs(filepath.Clean(trimmed))
	if err != nil {
		return true, "unresolvable path"
	}
	vol := filepath.VolumeName(cleaned)
	if vol != "" && strings.EqualFold(cleaned, vol+`\`) {
		return true, "drive root is protected"
	}
	if filepath.ToSlash(cleaned) == "/" {
		return true, "filesystem root is protected"
	}
	if home, herr := os.UserHomeDir(); herr == nil && home != "" && strings.EqualFold(filepath.Clean(home), cleaned) {
		return true, "user home root is protected"
	}
	if hasSegment(strings.ToLower(filepath.ToSlash(cleaned)), ".git") {
		return true, ".git metadata is protected"
	}
	if cat, safety := ClassifyPath(cleaned); safety == SafetyProtected {
		return true, fmt.Sprintf("%s is protected", cat)
	}
	return false, ""
}

// KnownTargets inspects preset cache/worktree directories for the current user.
func KnownTargets() []DirUsage {
	profile, _ := os.UserHomeDir()
	local := filepath.Join(profile, "AppData", "Local")
	roaming := filepath.Join(profile, "AppData", "Roaming")
	candidates := []string{
		filepath.Join(profile, ".gemini", "antigravity", "worktrees"),
		filepath.Join(profile, ".gemini", "antigravity", "brain"),
		filepath.Join(profile, ".gemini", "antigravity", "conversations"),
		filepath.Join(profile, ".bun", "install", "cache"),
		filepath.Join(profile, ".cargo", "registry", "cache"),
		filepath.Join(local, "@opencodedesktop-updater"),
		filepath.Join(local, "@genieworkbuddy-desktop-updater"),
		filepath.Join(local, "antigravity-updater"),
		filepath.Join(local, "Google", "Chrome", "User Data", "Default", "Cache"),
		filepath.Join(local, "Microsoft", "Edge", "User Data", "Default", "Cache"),
		filepath.Join(local, "npm-cache"),
		filepath.Join(local, "Temp"),
		filepath.Join(local, "pnpm"),
		filepath.Join(roaming, "npm-cache"),
		filepath.Join(local, "ms-playwright"),
		filepath.Join(local, "ms-playwright-mcp"),
	}
	if cacheDir, err := os.UserCacheDir(); err == nil && cacheDir != "" {
		candidates = append(candidates, filepath.Join(cacheDir, "go-build"))
	}
	if runtime.GOOS != "windows" {
		candidates = append(candidates,
			"/tmp",
			filepath.Join(profile, ".cache", "go-build"),
			filepath.Join(profile, ".npm"),
			filepath.Join(profile, ".cache", "pip"),
			filepath.Join(profile, ".cache", "uv"),
			filepath.Join(profile, ".cache", "ms-playwright"),
			"/var/cache/apt/archives",
		)
	}

	seen := make(map[string]struct{}, len(candidates))
	out := make([]DirUsage, 0, len(candidates))
	for _, p := range candidates {
		cleaned := filepath.Clean(p)
		key := strings.ToLower(cleaned)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		fi, err := os.Lstat(cleaned)
		if err != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
			continue
		}
		var agg dirAgg
		visited := 0
		sizeDir(cleaned, &agg, &visited, 200000)
		cat, safety := ClassifyPath(cleaned)
		out = append(out, DirUsage{
			Path:      cleaned,
			Name:      filepath.Base(cleaned),
			Bytes:     agg.bytes,
			FileCount: agg.files,
			Category:  cat,
			Safety:    safety,
			RiskTier:  RiskTierForSafety(safety),
			Depth:     0,
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Bytes > out[j].Bytes })
	return out
}
