package report

import (
	"context"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/A-L-L-A-H/mw-agyhost/internal/buildinfo"
	"github.com/A-L-L-A-H/mw-agyhost/internal/discovery"
	"github.com/A-L-L-A-H/mw-agyhost/internal/taskos"
)

// AuditHook is called once after a report and its HTML copy are written.
type AuditHook func(action, actor string, meta map[string]any) error

// ToastHook is called to send a toast notification after report generation.
type ToastHook func(ctx context.Context, title, message string) error

type Input struct {
	DataDir    string
	Discovery  discovery.DiscoveryState
	TaskOS     taskos.Status
	KillSwitch bool

	// Optional deterministic fields.  When Now is zero, Generate uses time.Now.
	Now         time.Time
	GeneratedAt time.Time
	HostName    string
	Runtime     string
	Swarm       []string
	Maintenance []string
	Approvals   []string
	AIUsage     []string
	Audit       AuditHook
	Toast       ToastHook
}

func Generate(in Input) (string, string, error) {
	return GenerateAt(in, in.Now)
}

// GenerateAt generates a report at a caller supplied time.  A zero time keeps
// the normal wall-clock behavior; it is primarily useful for deterministic
// callers and tests.
func GenerateAt(in Input, now time.Time) (string, string, error) {
	if err := os.MkdirAll(filepath.Join(in.DataDir, "reports"), 0o700); err != nil {
		return "", "", err
	}
	if now.IsZero() {
		now = time.Now()
	}
	now = now.UTC()
	date := now.Format("2006-01-02")
	path := filepath.Join(in.DataDir, "reports", date+".md")

	var b strings.Builder
	fmt.Fprintf(&b, "# AGY Host Daily Report — %s\n\n", date)
	fmt.Fprintf(&b, "Generated: %s\n", now.Format(time.RFC3339Nano))
	fmt.Fprintf(&b, "Build: %s\n", buildinfo.String())
	fmt.Fprintf(&b, "Posture: local-first, read-only by default\n")
	fmt.Fprintf(&b, "Kill Switch: %t\n\n", in.KillSwitch)

	fmt.Fprintf(&b, "## 1. Header / Posture\n")
	fmt.Fprintf(&b, "- Safety tier default: 0 (silent read-only)\n")
	fmt.Fprintf(&b, "- Egress: denied unless explicit allow\n\n")

	fmt.Fprintf(&b, "## 2. Host Health\n")
	hostName := strings.TrimSpace(in.HostName)
	if hostName == "" {
		if name, err := os.Hostname(); err == nil {
			hostName = name
		}
	}
	if hostName != "" {
		fmt.Fprintf(&b, "- Host: %s\n", hostName)
	} else {
		b.WriteString("- Host: unavailable\n")
	}
	runtimeName := strings.TrimSpace(in.Runtime)
	if runtimeName == "" {
		runtimeName = fmt.Sprintf("%s %s/%s", runtime.Version(), runtime.GOOS, runtime.GOARCH)
	}
	fmt.Fprintf(&b, "- Runtime: %s (CGO_ENABLED=0)\n", runtimeName)
	if in.Discovery.LastScan != "" {
		fmt.Fprintf(&b, "- Last discovery scan: %s\n", in.Discovery.LastScan)
	}
	b.WriteString("\n")

	fmt.Fprintf(&b, "## 3. Local Services\n")
	services := append([]discovery.ServiceInfo(nil), in.Discovery.Services...)
	sort.Slice(services, func(i, j int) bool {
		if services[i].Port != services[j].Port {
			return services[i].Port < services[j].Port
		}
		if services[i].Name != services[j].Name {
			return services[i].Name < services[j].Name
		}
		return services[i].PID < services[j].PID
	})
	if len(services) == 0 {
		b.WriteString("- No services detected\n")
	} else {
		for _, svc := range services {
			fmt.Fprintf(&b, "- %s on 127.0.0.1:%d (pid=%d, signed=%t)\n", svc.Name, svc.Port, svc.PID, svc.Signed)
		}
	}
	b.WriteString("\n")

	fmt.Fprintf(&b, "## 4. TaskOS Digest\n")
	if in.TaskOS.Online {
		b.WriteString("- TaskOS: online\n")
	} else {
		b.WriteString("- TaskOS: offline\n")
	}
	checks := make([]string, 0, len(in.TaskOS.Checks))
	for name := range in.TaskOS.Checks {
		checks = append(checks, name)
	}
	sort.Strings(checks)
	for _, name := range checks {
		fmt.Fprintf(&b, "- Check %s: %s\n", name, in.TaskOS.Checks[name])
	}
	warnings := append([]string(nil), in.TaskOS.Warnings...)
	sort.Strings(warnings)
	for _, w := range uniqueSorted(warnings) {
		fmt.Fprintf(&b, "- Warning: %s\n", w)
	}
	b.WriteString("\n")

	fmt.Fprintf(&b, "## 5. Swarm / Agent Status\n")
	if len(in.Swarm) == 0 {
		b.WriteString("- No active native swarm workers (Doodlebook-first local router policy)\n")
	} else {
		for _, item := range uniqueSorted(append([]string(nil), in.Swarm...)) {
			fmt.Fprintf(&b, "- %s\n", item)
		}
	}
	b.WriteString("\n")

	fmt.Fprintf(&b, "## 6. Maintenance / Quarantine\n")
	if len(in.Maintenance) == 0 {
		b.WriteString("- No maintenance actions executed today\n")
	} else {
		for _, item := range uniqueSorted(append([]string(nil), in.Maintenance...)) {
			fmt.Fprintf(&b, "- %s\n", item)
		}
	}
	b.WriteString("\n")

	fmt.Fprintf(&b, "## 7. Safety / Approvals\n")
	if len(in.Approvals) == 0 {
		b.WriteString("- No Tier-2/3 approvals requested today\n")
	} else {
		for _, item := range uniqueSorted(append([]string(nil), in.Approvals...)) {
			fmt.Fprintf(&b, "- %s\n", item)
		}
	}
	b.WriteString("\n")

	fmt.Fprintf(&b, "## 8. AI Usage (redacted)\n")
	if len(in.AIUsage) == 0 {
		b.WriteString("- Chat requests processed locally; no secrets logged\n")
	} else {
		for _, item := range uniqueSorted(append([]string(nil), in.AIUsage...)) {
			fmt.Fprintf(&b, "- %s\n", item)
		}
	}
	b.WriteString("\n")

	fmt.Fprintf(&b, "## 9. Next Best Action\n")
	if in.KillSwitch {
		b.WriteString("- Keep the kill switch active until pending mutations are reviewed\n")
	} else if in.TaskOS.StalePID {
		b.WriteString("- Validate and clean up stale TaskOS PID file (user confirmation required)\n")
	} else {
		discoveryWarnings := uniqueSorted(append([]string(nil), in.Discovery.Warnings...))
		if len(discoveryWarnings) > 0 {
			for _, w := range discoveryWarnings {
				fmt.Fprintf(&b, "- %s\n", w)
			}
		} else {
			b.WriteString("- No action required\n")
		}
	}

	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		return "", "", err
	}
	htmlPath := strings.TrimSuffix(path, ".md") + ".html"
	htmlBody := "<!doctype html><meta charset='utf-8'><pre>" + html.EscapeString(b.String()) + "</pre>"
	if err := os.WriteFile(htmlPath, []byte(htmlBody), 0o600); err != nil {
		return "", "", err
	}
	if in.Audit != nil {
		_ = in.Audit("report.generate", "host", map[string]any{"md": path, "html": htmlPath, "date": date})
	}
	// Send toast notification (non-blocking)
	if in.Toast != nil {
		_ = in.Toast(context.Background(), "Daily Report Generated", fmt.Sprintf("Report saved to %s and %s", path, htmlPath))
	}
	return path, htmlPath, nil
}

func uniqueSorted(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	sort.Strings(items)
	out := items[:0]
	for _, item := range items {
		if item == "" {
			continue
		}
		if len(out) == 0 || out[len(out)-1] != item {
			out = append(out, item)
		}
	}
	return out
}

func Latest(dataDir string) (string, error) {
	dir := filepath.Join(dataDir, "reports")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	var latest string
	for _, e := range entries {
		if e.Type().IsRegular() && strings.HasSuffix(e.Name(), ".md") && e.Name() > latest {
			latest = e.Name()
		}
	}
	if latest == "" {
		return "", os.ErrNotExist
	}
	return filepath.Join(dir, latest), nil
}
