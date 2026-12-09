package tray

import "testing"

func TestStatusIconMasksAreDistinctWithoutColour(t *testing.T) {
	statuses := []Status{
		StatusHealthy,
		StatusApprovalPending,
		StatusDegraded,
		StatusKillSwitch,
		StatusBusy,
	}
	masks := make(map[Status]statusIconMask, len(statuses))
	for _, status := range statuses {
		masks[status] = statusIconMaskFor(status)
	}
	for i, left := range statuses {
		for _, right := range statuses[i+1:] {
			diff := iconMaskDifference(masks[left], masks[right])
			if diff < 8 {
				t.Errorf("icon masks for %s and %s differ by only %d pixels; want >= 8 non-colour cue pixels", left, right, diff)
			}
		}
	}
}

func TestStatusIconMasksUseExpectedShapeCues(t *testing.T) {
	healthy := statusIconMaskFor(StatusHealthy)
	approval := statusIconMaskFor(StatusApprovalPending)
	degraded := statusIconMaskFor(StatusDegraded)
	kill := statusIconMaskFor(StatusKillSwitch)
	busy := statusIconMaskFor(StatusBusy)

	if !healthy[16][16] {
		t.Error("healthy icon should be filled at the centre")
	}
	if !approval[16][16] || approval[16][11] || !approval[16][4] {
		t.Error("approval icon should be a ring with a centre dot and a hollow band")
	}
	if !degraded[4][16] || degraded[28][0] {
		t.Error("degraded icon should render as a triangle")
	}
	if !kill[3][3] || kill[16][16] {
		t.Error("kill-switch icon should render as a square with a horizontal cut-out")
	}
	if busy[16][16] {
		t.Error("busy icon should be a hollow ring")
	}
}

func iconMaskDifference(a, b statusIconMask) int {
	diff := 0
	for y := 0; y < statusIconSize; y++ {
		for x := 0; x < statusIconSize; x++ {
			if a[y][x] != b[y][x] {
				diff++
			}
		}
	}
	return diff
}
