package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/A-L-L-A-H/mw-agyhost/internal/sweeper"
)

func runSweep(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("agy-hostctl sweep", flag.ContinueOnError)
	fs.SetOutput(stderr)

	showDrives := fs.Bool("drives", false, "list ready drives/mountpoints")
	showAudit := fs.Bool("audit", false, "audit drives and known cleanable targets (R0)")
	showEmpire := fs.Bool("empire", false, "summarize Empire Sweep cache domains (R0)")
	showWatchdog := fs.Bool("watchdog", false, "evaluate disk watchdog alerts (R0)")
	scanRoot := fs.String("scan", "", "scan directory path (R0)")
	scanDepth := fs.Int("depth", 4, "max scan directory depth")
	scanEntries := fs.Int("max-entries", 80000, "max filesystem entries to inspect during scan")
	cleanSafe := fs.Bool("clean-safe", false, "clean targets (dry-run by default unless --apply --confirm <token> is set)")
	applyFlag := fs.Bool("apply", false, "apply live deletion (requires --confirm)")
	confirmToken := fs.String("confirm", "", "explicit confirmation token required when --apply is set")
	allowCaution := fs.Bool("allow-caution", false, "allow R2 caution targets during confirmed --apply")
	confirmGuard := fs.Bool("confirm-guard", false, "opt-in override for active process-guard locks")
	customPath := fs.String("path", "", "explicit target directory path for --clean-safe")
	asJSON := fs.Bool("json", false, "emit JSON output")

	if err := fs.Parse(args); err != nil {
		return 2
	}

	modeCount := countTrue(*showDrives, *showAudit, *showEmpire, *showWatchdog, strings.TrimSpace(*scanRoot) != "", *cleanSafe)
	if modeCount == 0 {
		*showAudit = true
	} else if modeCount > 1 {
		_, _ = fmt.Fprintln(stderr, "error: specify only one of --drives, --audit, --empire, --watchdog, --scan, or --clean-safe")
		return 2
	}

	switch {
	case *showDrives:
		return outputDrives(stdout, *asJSON)
	case *showEmpire:
		return outputEmpire(stdout, *asJSON)
	case *showWatchdog:
		return outputWatchdog(stdout, *confirmGuard, *asJSON)
	case *showAudit:
		return outputAudit(stdout, *asJSON)
	case strings.TrimSpace(*scanRoot) != "":
		return outputScan(ctx, stdout, stderr, *scanRoot, *scanDepth, *scanEntries, *asJSON)
	case *cleanSafe:
		return executeClean(ctx, stdout, stderr, cleanCommandArgs{
			apply:        *applyFlag,
			confirmToken: *confirmToken,
			allowCaution: *allowCaution,
			confirmGuard: *confirmGuard,
			customPath:   strings.TrimSpace(*customPath),
			asJSON:       *asJSON,
		})
	}
	return 0
}

type cleanCommandArgs struct {
	apply        bool
	confirmToken string
	allowCaution bool
	confirmGuard bool
	customPath   string
	asJSON       bool
}

func executeClean(ctx context.Context, stdout, stderr io.Writer, opts cleanCommandArgs) int {
	dryRun := !opts.apply
	if opts.apply && strings.TrimSpace(opts.confirmToken) == "" {
		_, _ = fmt.Fprintln(stderr, "clean refused: --apply requires explicit non-empty --confirm <token>")
		return 2
	}

	var targets []string
	var skipped []string
	if opts.customPath != "" {
		if blocked, reason := sweeper.ProtectedPath(opts.customPath); blocked {
			_, _ = fmt.Fprintf(stderr, "clean refused: protected path %q (%s)\n", opts.customPath, reason)
			return 1
		}
		targets = []string{opts.customPath}
	} else {
		targets, skipped = sweeper.ResolveSafeTargets(opts.confirmGuard)
	}

	result, err := sweeper.Clean(ctx, targets, sweeper.CleanOptions{
		DryRun:             dryRun,
		ExplicitConfirm:    opts.apply,
		ConfirmationToken:  opts.confirmToken,
		AllowCaution:       opts.allowCaution,
		BypassProcessGuard: opts.confirmGuard,
	})
	if len(skipped) > 0 {
		result.Blocked = append(result.Blocked, skipped...)
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "clean failed: %v\n", err)
		return 1
	}
	if opts.asJSON {
		_ = json.NewEncoder(stdout).Encode(result)
		return 0
	}
	mode := "DRY-RUN"
	if !result.DryRun {
		mode = "LIVE"
	}
	_, _ = fmt.Fprintf(stdout, "agy-hostctl sweep [%s]: freed=%s deleted=%d busy=%d blocked=%d\n",
		mode, formatBytes(result.FreedBytes), result.DeletedFiles, result.SkippedBusy, len(result.Blocked))
	return 0
}

func outputDrives(stdout io.Writer, asJSON bool) int {
	drives := sweeper.ListDrives()
	if asJSON {
		_ = json.NewEncoder(stdout).Encode(drives)
		return 0
	}
	for _, d := range drives {
		_, _ = fmt.Fprintf(stdout, "%s\tfree=%s\ttotal=%s\tused=%d%%\tstatus=%s\n",
			d.Drive, formatBytes(d.Free), formatBytes(d.Total), d.UsedPct, d.Status)
	}
	return 0
}

func outputEmpire(stdout io.Writer, asJSON bool) int {
	emp := sweeper.BuildEmpireSweepSummary("")
	if asJSON {
		_ = json.NewEncoder(stdout).Encode(emp)
		return 0
	}
	_, _ = fmt.Fprintf(stdout, "Empire Sweep (%s): total=%s safe=%s\n",
		emp.GeneratedAt, formatBytes(emp.TotalReclaimBytes), formatBytes(emp.SafeReclaimBytes))
	for _, g := range emp.Groups {
		_, _ = fmt.Fprintf(stdout, "  [%s/%s] %s (%s): %s across %d files (%d present)\n",
			g.RiskTier, strings.ToUpper(g.Safety), g.Label, g.Domain, formatBytes(g.ReclaimBytes), g.FileCount, g.PresentTargets)
	}
	return 0
}

func outputWatchdog(stdout io.Writer, optIn, asJSON bool) int {
	cfg := sweeper.DefaultTrayWatchdogConfig()
	cfg.AutoSweepOptIn = optIn
	alerts := sweeper.EvaluateTrayWatchdog(sweeper.ListDrives(), cfg)
	if asJSON {
		_ = json.NewEncoder(stdout).Encode(alerts)
		return 0
	}
	for _, a := range alerts {
		_, _ = fmt.Fprintf(stdout, "%s\tlevel=%s\tused=%d%%\tfree=%s\tconfirm=%v\n",
			a.Drive, a.Level, a.UsedPct, formatBytes(a.FreeBytes), a.RequiresConfirmation)
	}
	return 0
}

func outputAudit(stdout io.Writer, asJSON bool) int {
	rep := sweeper.BuildAuditReport()
	if asJSON {
		_ = json.NewEncoder(stdout).Encode(rep)
		return 0
	}
	_, _ = fmt.Fprintf(stdout, "Sweeper Audit (%s): %d drives (%d critical), safe=%s, caution=%s\n",
		rep.GeneratedAt, len(rep.Drives), rep.CriticalDrives, formatBytes(rep.SafeBytes), formatBytes(rep.CautionBytes))
	for _, t := range rep.Targets {
		_, _ = fmt.Fprintf(stdout, "  [%s/%s] %s (%s) -> %s\n",
			t.RiskTier, strings.ToUpper(t.Safety), formatBytes(t.Bytes), t.Category, t.Path)
	}
	return 0
}

func outputScan(ctx context.Context, stdout, stderr io.Writer, root string, depth, entries int, asJSON bool) int {
	rep, err := sweeper.ScanDirectory(ctx, root, depth, entries)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "scan failed: %v\n", err)
		return 1
	}
	if asJSON {
		_ = json.NewEncoder(stdout).Encode(rep)
		return 0
	}
	_, _ = fmt.Fprintf(stdout, "Scan %s: %s across %d files (%dms)\n",
		rep.RootPath, formatBytes(rep.ScannedBytes), rep.ScannedFiles, rep.DurationMs)
	for i, d := range rep.TopDirectories {
		if i >= 15 {
			break
		}
		_, _ = fmt.Fprintf(stdout, "  [%s/%s] %s (%s) -> %s\n",
			d.RiskTier, strings.ToUpper(d.Safety), formatBytes(d.Bytes), d.Category, d.Path)
	}
	return 0
}

func countTrue(vals ...bool) int {
	n := 0
	for _, v := range vals {
		if v {
			n++
		}
	}
	return n
}

func formatBytes(b int64) string {
	const (
		kb = 1024
		mb = kb * 1024
		gb = mb * 1024
	)
	switch {
	case b >= gb:
		return fmt.Sprintf("%.2f GB", float64(b)/float64(gb))
	case b >= mb:
		return fmt.Sprintf("%.1f MB", float64(b)/float64(mb))
	case b >= kb:
		return fmt.Sprintf("%.1f KB", float64(b)/float64(kb))
	default:
		return fmt.Sprintf("%d B", b)
	}
}
