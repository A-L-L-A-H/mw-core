package sweeper

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DryRunClean simulates cleanup across paths without deleting any files.
func DryRunClean(ctx context.Context, paths []string) (CleanResult, error) {
	return Clean(ctx, paths, CleanOptions{DryRun: true})
}

// Clean validates each target against R0-R4 safety rules and either simulates
// cleanup (DryRun=true) or deletes directory contents when explicitly confirmed.
// Live deletion fails closed with ErrConfirmationRequired unless both
// ExplicitConfirm=true and a non-empty ConfirmationToken are supplied.
func Clean(ctx context.Context, paths []string, opts CleanOptions) (CleanResult, error) {
	confirmed := !opts.DryRun && opts.ExplicitConfirm && strings.TrimSpace(opts.ConfirmationToken) != ""
	result := CleanResult{
		Paths:     append([]string(nil), paths...),
		DryRun:    opts.DryRun,
		Confirmed: confirmed,
		Blocked:   []string{},
		Errors:    []string{},
	}

	if !opts.DryRun && !confirmed {
		return result, ErrConfirmationRequired
	}

	var guardConfirm *GuardConfirmation
	if opts.BypassProcessGuard {
		procs := opts.ConfirmedProcesses
		if len(procs) == 0 {
			procs = []string{"*"}
		}
		guardConfirm = &GuardConfirmation{
			OptInOverride:      true,
			ConfirmedProcesses: procs,
			ConfirmationToken:  opts.ConfirmationToken,
		}
	}

	for _, raw := range paths {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		if blocked, reason := ProtectedPath(raw); blocked {
			msg := fmt.Sprintf("%s: blocked (%s)", raw, reason)
			result.Blocked = append(result.Blocked, msg)
			result.Errors = append(result.Errors, msg)
			continue
		}

		cleaned, err := filepath.Abs(filepath.Clean(raw))
		if err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("%s: %v", raw, err))
			continue
		}

		info, err := os.Lstat(cleaned)
		if err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("%s: %v", raw, err))
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 || info.Mode()&os.ModeIrregular != 0 {
			msg := fmt.Sprintf("%s: blocked (reparse point or symlink)", raw)
			result.Blocked = append(result.Blocked, msg)
			result.Errors = append(result.Errors, msg)
			continue
		}
		if !info.IsDir() {
			msg := fmt.Sprintf("%s: blocked (target must be a directory)", raw)
			result.Blocked = append(result.Blocked, msg)
			result.Errors = append(result.Errors, msg)
			continue
		}

		_, safety := ClassifyPath(cleaned)
		if safety == SafetyProtected {
			msg := fmt.Sprintf("%s: blocked (R4 protected)", raw)
			result.Blocked = append(result.Blocked, msg)
			result.Errors = append(result.Errors, msg)
			continue
		}
		if !opts.DryRun && safety == SafetyCaution && !opts.AllowCaution {
			msg := fmt.Sprintf("%s: blocked (R2 caution target requires AllowCaution)", raw)
			result.Blocked = append(result.Blocked, msg)
			result.Errors = append(result.Errors, msg)
			continue
		}

		if reports, _ := CheckPath(cleaned); len(reports) > 0 {
			decision := EvaluateConfirmation(cleaned, reports, guardConfirm)
			if !decision.Allowed {
				result.Blocked = append(result.Blocked, decision.Reason)
				result.Errors = append(result.Errors, decision.Reason)
				continue
			}
		}

		if opts.DryRun {
			var agg dirAgg
			visited := 0
			sizeDir(cleaned, &agg, &visited, 200000)
			result.FreedBytes += agg.bytes
			result.DeletedFiles += agg.files
			continue
		}

		freed, files, busy, errs := cleanDirContents(ctx, cleaned)
		result.FreedBytes += freed
		result.DeletedFiles += files
		result.SkippedBusy += busy
		result.Errors = append(result.Errors, errs...)
	}

	return result, nil
}

// ResolveSafeTargets returns R1 SafetySafe preset paths not locked by active processes.
func ResolveSafeTargets(bypassProcessGuard bool) ([]string, []string) {
	targets := make([]string, 0)
	skipped := make([]string, 0)
	for _, t := range KnownTargets() {
		if t.Safety != SafetySafe || t.Bytes == 0 {
			continue
		}
		if !bypassProcessGuard {
			if reports, _ := CheckPath(t.Path); len(reports) > 0 {
				decision := EvaluateConfirmation(t.Path, reports, nil)
				if !decision.Allowed {
					skipped = append(skipped, decision.Reason)
					continue
				}
			}
		}
		targets = append(targets, t.Path)
	}
	return targets, skipped
}

func cleanDirContents(ctx context.Context, dir string) (freed, files, busy int64, errs []string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		errs = append(errs, fmt.Sprintf("%s: %v", dir, err))
		return
	}
	for _, entry := range entries {
		if ctx.Err() != nil {
			return
		}
		full := filepath.Join(dir, entry.Name())
		info, statErr := os.Lstat(full)
		if statErr != nil {
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 || info.Mode()&os.ModeIrregular != 0 {
			continue
		}
		if entry.IsDir() {
			var agg dirAgg
			visited := 0
			sizeDir(full, &agg, &visited, 200000)
			if rmErr := os.RemoveAll(full); rmErr != nil {
				busy++
				errs = append(errs, fmt.Sprintf("%s: busy or locked", full))
			} else {
				freed += agg.bytes
				files += agg.files
			}
			continue
		}
		if rmErr := os.Remove(full); rmErr != nil {
			busy++
		} else {
			freed += info.Size()
			files++
		}
	}
	return
}
