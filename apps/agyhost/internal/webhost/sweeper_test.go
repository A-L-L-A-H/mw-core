package webhost_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/A-L-L-A-H/mw-agyhost/internal/sweeper"
)

func TestWebHostSweeperReadOnlyEndpoints(t *testing.T) {
	ux := startUXServer(t, nil)

	res, body := ux.get(t, "/api/sweeper/audit")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for /api/sweeper/audit, got %d: %s", res.StatusCode, string(body))
	}
	var audit sweeper.AuditReport
	if err := json.Unmarshal(body, &audit); err != nil {
		t.Fatalf("invalid audit JSON: %v", err)
	}

	res, body = ux.get(t, "/api/sweeper/empire")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for /api/sweeper/empire, got %d: %s", res.StatusCode, string(body))
	}
	var emp sweeper.EmpireSweepSummary
	if err := json.Unmarshal(body, &emp); err != nil {
		t.Fatalf("invalid empire JSON: %v", err)
	}
	if len(emp.Groups) != 5 {
		t.Fatalf("expected 5 empire groups, got %d", len(emp.Groups))
	}

	res, body = ux.get(t, "/api/sweeper/watchdog")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for /api/sweeper/watchdog, got %d: %s", res.StatusCode, string(body))
	}
	var wd struct {
		Alerts []sweeper.TrayWatchdogAlert `json:"alerts"`
	}
	if err := json.Unmarshal(body, &wd); err != nil {
		t.Fatalf("invalid watchdog JSON: %v", err)
	}
	if len(wd.Alerts) == 0 {
		t.Fatal("expected at least one watchdog drive alert")
	}
}
