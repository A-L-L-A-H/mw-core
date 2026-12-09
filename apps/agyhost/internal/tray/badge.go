// Package tray provides platform-neutral badge/status modeling.
package tray

// Status is the host health badge state.
type Status string

const (
	// StatusHealthy means the host is operating normally.
	StatusHealthy Status = "healthy"
	// StatusApprovalPending means approvals await action with the given count.
	StatusApprovalPending Status = "approval_pending"
	// StatusDegraded means the host is operating with reduced capability.
	StatusDegraded Status = "degraded"
	// StatusKillSwitch means the host kill-switch is engaged.
	StatusKillSwitch Status = "kill_switch"
	// StatusBusy means the host is busy processing work.
	StatusBusy Status = "busy"
)

// Badge is the tray badge/status model.
type Badge struct {
	// Status is the current badge state.
	Status Status
	// Count is the pending-item count, meaningful for approval_pending.
	Count int
	// Label is an optional short human-readable label shown on the badge.
	Label string
}

// Healthy returns a healthy badge.
func Healthy() Badge { return Badge{Status: StatusHealthy, Count: 0, Label: "OK"} }

// ApprovalPending returns an approval_pending badge with the given count.
func ApprovalPending(count int) Badge {
	return Badge{Status: StatusApprovalPending, Count: count, Label: "Approvals"}
}

// Degraded returns a degraded badge.
func Degraded() Badge { return Badge{Status: StatusDegraded, Count: 0, Label: "Degraded"} }

// KillSwitch returns a kill_switch badge.
func KillSwitch() Badge { return Badge{Status: StatusKillSwitch, Count: 0, Label: "Kill Switch"} }

// Busy returns a busy badge.
func Busy() Badge { return Badge{Status: StatusBusy, Count: 0, Label: "Busy"} }

// IsHealthy reports whether the badge is healthy.
func (b Badge) IsHealthy() bool { return b.Status == StatusHealthy }

// PendingCount returns the pending count for approval_pending, zero otherwise.
func (b Badge) PendingCount() int {
	if b.Status == StatusApprovalPending {
		return b.Count
	}
	return 0
}

const statusIconSize = 32

// statusIconMask is the platform-neutral silhouette used to rasterise tray
// icons. true means opaque. This deliberately lives outside the Windows file
// so the shape cues can be tested on any platform.
type statusIconMask [statusIconSize][statusIconSize]bool

// statusIconMaskFor returns the opaque-pixel mask for a status. Colour is not
// represented here: every state has a distinct silhouette or cut-out so it
// remains distinguishable without colour.
func statusIconMaskFor(status Status) statusIconMask {
	var m statusIconMask
	const (
		cx     = 15.5
		cy     = 15.5
		radius = 13.0
	)

	switch status {
	case StatusHealthy:
		fillIconDisk(&m, cx, cy, radius, true)
	case StatusApprovalPending:
		// Ring with a centre dot: approvals are waiting for attention.
		fillIconDisk(&m, cx, cy, radius, true)
		fillIconDisk(&m, cx, cy, 9.0, false)
		fillIconDisk(&m, cx, cy, 3.5, true)
	case StatusDegraded:
		fillIconTriangle(&m, iconPoint{x: 16, y: 2}, iconPoint{x: 30, y: 28}, iconPoint{x: 2, y: 28}, true)
	case StatusKillSwitch:
		// Square with a horizontal bar cut-out: a hard stop state.
		fillIconRect(&m, 3, 3, 28, 28, true)
		fillIconRect(&m, 7, 14, 24, 17, false)
	case StatusBusy:
		// Hollow ring: activity without an explicit action waiting.
		fillIconDisk(&m, cx, cy, radius, true)
		fillIconDisk(&m, cx, cy, 7.5, false)
	default:
		fillIconDisk(&m, cx, cy, radius, true)
	}
	return m
}

type iconPoint struct {
	x int
	y int
}

func fillIconDisk(m *statusIconMask, cx, cy, radius float64, value bool) {
	minX := iconClamp(int(cx-radius), 0, statusIconSize-1)
	maxX := iconClamp(int(cx+radius), 0, statusIconSize-1)
	minY := iconClamp(int(cy-radius), 0, statusIconSize-1)
	maxY := iconClamp(int(cy+radius), 0, statusIconSize-1)
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			dx := float64(x) - cx
			dy := float64(y) - cy
			if dx*dx+dy*dy <= radius*radius {
				m[y][x] = value
			}
		}
	}
}

func fillIconRect(m *statusIconMask, x0, y0, x1, y1 int, value bool) {
	x0 = iconClamp(x0, 0, statusIconSize-1)
	x1 = iconClamp(x1, 0, statusIconSize-1)
	y0 = iconClamp(y0, 0, statusIconSize-1)
	y1 = iconClamp(y1, 0, statusIconSize-1)
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			m[y][x] = value
		}
	}
}

func fillIconTriangle(m *statusIconMask, a, b, c iconPoint, value bool) {
	for y := 0; y < statusIconSize; y++ {
		for x := 0; x < statusIconSize; x++ {
			if iconPointInTriangle(iconPoint{x: x, y: y}, a, b, c) {
				m[y][x] = value
			}
		}
	}
}

func iconPointInTriangle(p, a, b, c iconPoint) bool {
	d1 := iconCross(a, b, p)
	d2 := iconCross(b, c, p)
	d3 := iconCross(c, a, p)
	hasNeg := d1 < 0 || d2 < 0 || d3 < 0
	hasPos := d1 > 0 || d2 > 0 || d3 > 0
	// The point is inside the triangle when all cross products share a sign.
	// Written with De Morgan applied so staticcheck's QF1001 stays quiet.
	return !hasNeg || !hasPos
}

func iconCross(a, b, c iconPoint) int {
	return (b.x-a.x)*(c.y-a.y) - (b.y-a.y)*(c.x-a.x)
}

func iconClamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
