package tray

import (
	"fmt"

	"github.com/A-L-L-A-H/mw-agyhost/internal/sweeper"
)

// EvaluateDiskWatchdog returns the latest R0 disk watchdog alerts from discovery
// state when available, falling back to a direct read-only drive evaluation.
func (a *App) EvaluateDiskWatchdog() []sweeper.TrayWatchdogAlert {
	if a != nil && a.radar != nil {
		if alerts := a.radar.GetState().DiskAlerts; len(alerts) > 0 {
			return alerts
		}
	}
	return sweeper.EvaluateTrayWatchdog(sweeper.ListDrives(), sweeper.DefaultTrayWatchdogConfig())
}

// DiskWatchdogSummary formats a concise status line for tray tooltips and diagnostics.
func (a *App) DiskWatchdogSummary() string {
	alerts := a.EvaluateDiskWatchdog()
	var critical, warn int
	var worstDrive string
	var worstPct int
	for _, al := range alerts {
		switch al.Level {
		case "critical":
			critical++
			if worstDrive == "" || al.UsedPct > worstPct {
				worstDrive, worstPct = al.Drive, al.UsedPct
			}
		case "warn":
			warn++
			if critical == 0 && (worstDrive == "" || al.UsedPct > worstPct) {
				worstDrive, worstPct = al.Drive, al.UsedPct
			}
		}
	}
	switch {
	case critical > 0:
		return fmt.Sprintf("Disk CRITICAL (%s %d%% used)", worstDrive, worstPct)
	case warn > 0:
		return fmt.Sprintf("Disk WARN (%s %d%% used)", worstDrive, worstPct)
	default:
		return "Disk OK"
	}
}

func (a *App) trayTooltip(b Badge) string {
	base := "AGY Host"
	switch b.Status {
	case StatusHealthy:
		base = "AGY Host - Healthy"
	case StatusApprovalPending:
		base = fmt.Sprintf("AGY Host - %d approval(s) pending", b.Count)
	case StatusDegraded:
		base = "AGY Host - Degraded"
	case StatusKillSwitch:
		base = "AGY Host - Kill Switch Engaged"
	case StatusBusy:
		base = "AGY Host - Busy"
	}
	disk := a.DiskWatchdogSummary()
	if disk != "" && disk != "Disk OK" {
		return base + " | " + disk
	}
	return base
}
