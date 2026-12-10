package sweeper

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type dirAgg struct {
	bytes int64
	files int64
}

// ListDrives returns all ready fixed drives or mountpoints with space and status.
func ListDrives() []DriveInfo {
	roots := listDriveRoots()
	drives := make([]DriveInfo, 0, len(roots))
	for _, root := range roots {
		info := DriveInfo{Drive: formatDriveName(root)}
		if total, free, ok := driveSpace(root); ok {
			info.Total, info.Free = total, free
			if total > 0 {
				pct := int((total - free) * 100 / total)
				info.UsedPct = pct
				switch {
				case pct >= 90 || free < 2<<30:
					info.Status = "critical"
				case pct >= 80:
					info.Status = "warn"
				default:
					info.Status = "ok"
				}
			}
		}
		drives = append(drives, info)
	}
	return drives
}

// BuildAuditReport performs a read-only R0 audit of drives and preset cache targets.
func BuildAuditReport() AuditReport {
	drives := ListDrives()
	targets := KnownTargets()
	var safeBytes, cautionBytes int64
	critical := 0
	for _, d := range drives {
		if d.Status == "critical" {
			critical++
		}
	}
	for _, t := range targets {
		switch t.Safety {
		case SafetySafe:
			safeBytes += t.Bytes
		case SafetyCaution:
			cautionBytes += t.Bytes
		}
	}
	return AuditReport{
		Drives:         drives,
		Targets:        targets,
		SafeBytes:      safeBytes,
		CautionBytes:   cautionBytes,
		CriticalDrives: critical,
		GeneratedAt:    time.Now().UTC().Format(time.RFC3339),
	}
}

// ScanDirectory walks rootPath up to maxDepth in read-only R0 mode, skipping
// symlinks/junctions to avoid double-counting, and returns ranked directories.
func ScanDirectory(ctx context.Context, rootPath string, maxDepth, maxEntries int) (ScanReport, error) {
	if strings.TrimSpace(rootPath) == "" {
		return ScanReport{}, fmt.Errorf("rootPath is required")
	}
	if maxDepth <= 0 {
		maxDepth = defaultMaxDepth
	}
	if maxEntries <= 0 {
		maxEntries = defaultMaxEntries
	}
	root := filepath.Clean(rootPath)
	if _, err := os.Lstat(root); err != nil {
		return ScanReport{}, err
	}
	started := time.Now()
	report := ScanReport{RootPath: root}

	var usage []DirUsage
	visited := 0

	var walk func(dir string, depth int) dirAgg
	walk = func(dir string, depth int) dirAgg {
		agg := dirAgg{}
		if ctx.Err() != nil || visited >= maxEntries {
			return agg
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return agg
		}
		for _, entry := range entries {
			visited++
			if visited >= maxEntries || ctx.Err() != nil {
				return agg
			}
			full := filepath.Join(dir, entry.Name())
			info, err := os.Lstat(full)
			if err != nil {
				continue
			}
			if info.Mode()&os.ModeSymlink != 0 || info.Mode()&os.ModeIrregular != 0 {
				continue
			}
			if entry.IsDir() {
				var child dirAgg
				if depth < maxDepth {
					child = walk(full, depth+1)
				} else {
					childVisited := 0
					sizeDir(full, &child, &childVisited, maxEntries)
				}
				agg.bytes += child.bytes
				agg.files += child.files
				cat, safety := ClassifyPath(full)
				usage = append(usage, DirUsage{
					Path:      full,
					Name:      entry.Name(),
					Bytes:     child.bytes,
					FileCount: child.files,
					Category:  cat,
					Safety:    safety,
					RiskTier:  RiskTierForSafety(safety),
					Depth:     depth,
				})
			} else {
				agg.bytes += info.Size()
				agg.files++
			}
		}
		return agg
	}

	total := walk(root, 1)
	report.ScannedBytes = total.bytes
	report.ScannedFiles = total.files
	report.TopDirectories = usage

	sort.SliceStable(report.TopDirectories, func(i, j int) bool {
		return report.TopDirectories[i].Bytes > report.TopDirectories[j].Bytes
	})
	for _, d := range report.TopDirectories {
		if d.Safety != SafetyProtected && d.Bytes > 50<<20 {
			report.Cleanable = append(report.Cleanable, d)
		}
	}
	if len(report.TopDirectories) > 60 {
		report.TopDirectories = report.TopDirectories[:60]
	}
	report.DurationMs = time.Since(started).Milliseconds()
	return report, nil
}

func sizeDir(dir string, agg *dirAgg, visited *int, maxEntries int) {
	if *visited >= maxEntries {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		*visited++
		if *visited >= maxEntries {
			return
		}
		full := filepath.Join(dir, entry.Name())
		info, err := os.Lstat(full)
		if err != nil {
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 || info.Mode()&os.ModeIrregular != 0 {
			continue
		}
		if entry.IsDir() {
			sizeDir(full, agg, visited, maxEntries)
		} else {
			agg.bytes += info.Size()
			agg.files++
		}
	}
}
