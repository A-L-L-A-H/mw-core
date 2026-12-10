package doodlebook

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Fixture helpers for the plan-sync suite. They live apart from the test bodies
// so the file carrying `TestPlanSync` stays inside the code-minimalism ratchet.

func writePlanSyncFixture(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	planDir := filepath.Join(root, ".plan", planSyncTestPlanID)
	if err := os.MkdirAll(filepath.Join(planDir, "waves"), 0o755); err != nil {
		t.Fatalf("create fixture plan dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(planDir, "manifest.json"), []byte(planSyncTestManifest), 0o644); err != nil {
		t.Fatalf("write fixture manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(planDir, "waves", "W1.json"), []byte(planSyncTestWave), 0o644); err != nil {
		t.Fatalf("write fixture wave: %v", err)
	}
	return root
}

func planSyncFixtureWavePath(root string) string {
	return filepath.Join(root, ".plan", planSyncTestPlanID, "waves", "W1.json")
}

func planSyncFileDigest(t *testing.T, path string) string {
	t.Helper()

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// planSyncTasks returns the tasks projected into one project.
func planSyncTasks(t *testing.T, app core.App, projectID string) []*core.Record {
	t.Helper()

	all, err := app.FindAllRecords("tasks")
	if err != nil {
		t.Fatalf("load tasks: %v", err)
	}
	out := make([]*core.Record, 0, len(all))
	for _, rec := range all {
		if rec.GetString("project") == projectID {
			out = append(out, rec)
		}
	}
	return out
}

func planSyncTaskByURN(t *testing.T, tasks []*core.Record, urn string) *core.Record {
	t.Helper()

	for _, rec := range tasks {
		if rec.GetString("urn") == urn {
			return rec
		}
	}
	t.Fatalf("no projected task for urn %s", urn)
	return nil
}

func planSyncTestUser(t *testing.T, app core.App) *core.Record {
	t.Helper()

	user, err := app.FindAuthRecordByEmail("users", "regular1@example.com")
	if err != nil {
		t.Fatalf("find test user: %v", err)
	}
	return user
}
