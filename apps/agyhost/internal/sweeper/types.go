// Package sweeper implements R0-R4 disk and cache auditing, process-lock
// guarding, and confirmation-gated cleanup for AGY Host.
package sweeper

import "errors"

// Safety tiers, matching the workspace R0-R4 risk convention.
const (
	SafetySafe      = "safe"      // R1: regenerable cache / build artifact
	SafetyCaution   = "caution"   // R2: app data / worktrees, review before delete
	SafetyProtected = "protected" // R4: system or root paths, never deletable
)

// RiskTier constants map sweeper classifications onto the R0-R4 safety model.
const (
	RiskR0 = "R0" // Read-only audit / dry-run
	RiskR1 = "R1" // Safe regenerable cache (explicit confirmation required)
	RiskR2 = "R2" // Caution app data / worktrees (explicit + caution opt-in)
	RiskR3 = "R3" // Admin / elevated guarded operation
	RiskR4 = "R4" // Protected system / root / .git path (never deletable)
)

const (
	defaultMaxDepth   = 4
	defaultMaxEntries = 80000
)

var (
	// ErrConfirmationRequired is returned when live deletion is requested
	// without explicit confirmation and a non-empty confirmation token.
	ErrConfirmationRequired = errors.New("sweeper: explicit confirmation required for live cleanup")
	// ErrProtectedPath is returned when an R4 protected path is targeted.
	ErrProtectedPath = errors.New("sweeper: target path is R4 protected")
)

// DirUsage describes a scanned or candidate directory and its safety tier.
type DirUsage struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	Bytes     int64  `json:"bytes"`
	FileCount int64  `json:"fileCount"`
	Category  string `json:"category"`
	Safety    string `json:"safety"`
	RiskTier  string `json:"riskTier"`
	Depth     int    `json:"depth"`
}

// DriveInfo summarizes space and alert status for one fixed drive or mountpoint.
type DriveInfo struct {
	Drive   string `json:"drive"`
	Label   string `json:"label"`
	Total   int64  `json:"total"`
	Free    int64  `json:"free"`
	UsedPct int    `json:"usedPct"`
	Status  string `json:"status"` // ok | warn | critical
}

// ScanReport holds the results of a bounded read-only R0 directory scan.
type ScanReport struct {
	RootPath       string     `json:"rootPath"`
	ScannedBytes   int64      `json:"scannedBytes"`
	ScannedFiles   int64      `json:"scannedFiles"`
	DurationMs     int64      `json:"durationMs"`
	TopDirectories []DirUsage `json:"topDirectories"`
	Cleanable      []DirUsage `json:"cleanable"`
}

// AuditReport summarizes all drives and preset cache targets in read-only R0 mode.
type AuditReport struct {
	Drives         []DriveInfo `json:"drives"`
	Targets        []DirUsage  `json:"targets"`
	SafeBytes      int64       `json:"safeBytes"`
	CautionBytes   int64       `json:"cautionBytes"`
	CriticalDrives int         `json:"criticalDrives"`
	GeneratedAt    string      `json:"generatedAt"`
}

// CleanOptions configures dry-run vs confirmation-gated live cleanup.
type CleanOptions struct {
	DryRun             bool
	ExplicitConfirm    bool
	ConfirmationToken  string
	AllowCaution       bool
	BypassProcessGuard bool
	ConfirmedProcesses []string
}

// CleanResult summarizes a dry-run simulation or confirmed live clean.
type CleanResult struct {
	Paths        []string `json:"paths"`
	DryRun       bool     `json:"dryRun"`
	Confirmed    bool     `json:"confirmed"`
	FreedBytes   int64    `json:"freedBytes"`
	DeletedFiles int64    `json:"deletedFiles"`
	SkippedBusy  int64    `json:"skippedBusy"`
	Blocked      []string `json:"blocked,omitempty"`
	Errors       []string `json:"errors,omitempty"`
}
