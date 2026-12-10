package doodlebook

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"doodlebook/hooks"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
)

const (
	planSyncTestPlanID = "doodlebook-sync-test-plan"
	planSyncTestURNA   = "urn:mw:work:fixture:W1/S1"
	planSyncTestURNB   = "urn:mw:work:fixture:W1/S2"
)

const planSyncTestManifest = `{
  "schema_version": "1.0.0",
  "plan_id": "doodlebook-sync-test-plan",
  "title": "Plan sync fixture",
  "repo": {"org": "A-L-L-A-H", "name": "ecosystem-control"},
  "lifecycle": {"status": "active"},
  "projections": {"taskos_project": "doodlebook-sync-test-plan"},
  "waves": [
    {
      "id": "W1",
      "title": "Fixture wave",
      "wave_file": ".plan/doodlebook-sync-test-plan/waves/W1.json",
      "spec_file": ".plan/doodlebook-sync-test-plan/specs/W1.md",
      "depends_on": []
    }
  ]
}`

const planSyncTestWave = `{
  "schema_version": "1.0.0",
  "plan_id": "doodlebook-sync-test-plan",
  "wave_id": "W1",
  "title": "Fixture wave",
  "tasks": [
    {
      "urn": "urn:mw:work:fixture:W1/S1",
      "code": "S1",
      "kind": "task",
      "title": "Fixture task one",
      "lifecycle": {"status": "backlog", "delivery_stage": "local", "model_tier": "standard", "risk_tier": "R2", "attempts": 0},
      "governance": {
        "owner_files": ["mw-core/apps/doodlebook/hooks/plan_sync.go"],
        "owner_globs": [],
        "invariants": [],
        "do_not": ["Never write to .plan bundles"]
      },
      "graph": {"depends_on": []},
      "knowledge": {"spec_files": [".plan/doodlebook-sync-test-plan/specs/W1.md"], "adr_files": []},
      "verification": {
        "commands": [{"cmd": "go build ./...", "expected_exit_code": 0}],
        "acceptance_criteria": ["Fixture task one is projected"]
      },
      "projections": {"taskos_code": "S1", "evidence_ref": ".plan/doodlebook-sync-test-plan/evidence/S1.proof.json"}
    },
    {
      "urn": "urn:mw:work:fixture:W1/S2",
      "code": "S2",
      "kind": "task",
      "title": "Fixture task two",
      "lifecycle": {"status": "todo", "delivery_stage": "local", "model_tier": "standard", "risk_tier": "R3", "attempts": 0},
      "governance": {
        "owner_files": ["mw-core/apps/doodlebook/doodlebook.go"],
        "owner_globs": ["mw-core/apps/doodlebook/*.go"],
        "invariants": [],
        "do_not": []
      },
      "graph": {"depends_on": ["W1/S1"]},
      "knowledge": {"spec_files": [], "adr_files": []},
      "verification": {
        "commands": [{"cmd": "go test ./ -run TestPlanSync -count=1", "expected_exit_code": 0}],
        "acceptance_criteria": ["Fixture task two depends on task one"]
      },
      "projections": {"taskos_code": "S2", "evidence_ref": ".plan/doodlebook-sync-test-plan/evidence/S2.proof.json"}
    }
  ]
}`

// writePlanSyncFixture materializes a read-only .plan bundle in a temp root.
func TestPlanSync(t *testing.T) {
	root := writePlanSyncFixture(t)
	wavePath := planSyncFixtureWavePath(root)
	beforeDigest := planSyncFileDigest(t, wavePath)

	app := setupMigratedTestApp(t)
	defer app.Cleanup()

	first, err := hooks.ImportPlanBundle(app, root, planSyncTestPlanID)
	if err != nil {
		t.Fatalf("first import failed: %v", err)
	}
	if first.Created != 2 || first.Updated != 0 || first.Skipped != 0 {
		t.Fatalf("first import counts = created:%d updated:%d skipped:%d, want 2/0/0", first.Created, first.Updated, first.Skipped)
	}
	if len(first.Errors) != 0 {
		t.Fatalf("first import reported errors: %v", first.Errors)
	}
	if first.Project == "" {
		t.Fatal("first import did not resolve a project")
	}

	tasks := planSyncTasks(t, app, first.Project)
	if len(tasks) != 2 {
		t.Fatalf("expected 2 projected tasks, got %d", len(tasks))
	}
	taskA := planSyncTaskByURN(t, tasks, planSyncTestURNA)
	taskB := planSyncTaskByURN(t, tasks, planSyncTestURNB)

	// Identity and governance live in columns, not in the task body.
	if taskA.GetString("urn") != planSyncTestURNA {
		t.Fatalf("urn column = %q, want %q", taskA.GetString("urn"), planSyncTestURNA)
	}
	if taskA.GetString("planId") != planSyncTestPlanID {
		t.Fatalf("planId column = %q, want %q", taskA.GetString("planId"), planSyncTestPlanID)
	}
	if want := ".plan/doodlebook-sync-test-plan/evidence/S1.proof.json"; taskA.GetString("evidenceRef") != want {
		t.Fatalf("evidenceRef column = %q, want %q", taskA.GetString("evidenceRef"), want)
	}

	var ownerFiles []string
	if err := taskA.UnmarshalJSONField("ownerFiles", &ownerFiles); err != nil {
		t.Fatalf("unmarshal ownerFiles: %v", err)
	}
	if len(ownerFiles) != 1 || ownerFiles[0] != "mw-core/apps/doodlebook/hooks/plan_sync.go" {
		t.Fatalf("ownerFiles = %v, want the bundle owner_files", ownerFiles)
	}

	var deps []string
	if err := taskB.UnmarshalJSONField("dependsOn", &deps); err != nil {
		t.Fatalf("unmarshal dependsOn: %v", err)
	}
	if len(deps) != 1 || deps[0] != taskA.Id {
		t.Fatalf("expected dependsOn to resolve to record id %q, got %v", taskA.Id, deps)
	}

	var globs []string
	if err := taskB.UnmarshalJSONField("ownerGlobs", &globs); err != nil {
		t.Fatalf("unmarshal ownerGlobs: %v", err)
	}
	if len(globs) != 2 || globs[0] != "mw-core/apps/doodlebook/doodlebook.go" || globs[1] != "mw-core/apps/doodlebook/*.go" {
		t.Fatalf("expected ownerGlobs to merge owner_files and owner_globs, got %v", globs)
	}

	if taskA.GetString("wave") != "W1" {
		t.Fatalf("expected wave W1, got %q", taskA.GetString("wave"))
	}
	if content := taskA.GetString("content"); content != "" {
		t.Fatalf("import wrote the task body: %q", content)
	}

	// A human edits the body; the import must never touch it again.
	humanBody := "Hand-written body for task two.\nKeep me byte-identical.\n"
	taskB.Set("content", humanBody)
	if err := app.Save(taskB); err != nil {
		t.Fatalf("save human content: %v", err)
	}

	// An agent completes task one: this execution state must survive re-imports.
	// A plan-bound task only reaches `done` through an independent verdict, so go
	// through the real flow rather than writing the status directly — the state
	// machine hook would otherwise park it back in `review`.
	if _, status, msg := hooks.ClaimAgentTask(app, taskA.Id, "agent-alpha", nil, 300); status != http.StatusOK {
		t.Fatalf("claim failed: %d %s", status, msg)
	}
	if _, _, status, msg := hooks.SubmitAgentProof(app, hooks.ProofInput{
		TaskID: taskA.Id,
		Agent:  "agent-alpha",
		Commands: []hooks.StoredCommand{
			{Cmd: "go -C mw-core/apps/doodlebook test ./... -count=1", ExitCode: 0},
		},
	}); status != http.StatusOK {
		t.Fatalf("submit proof failed: %d %s", status, msg)
	}
	if _, status, msg := hooks.ReviewAgentTask(app, hooks.ReviewInput{
		TaskID: taskA.Id, Reviewer: "reviewer-b", Verdict: "QA_PASS",
	}); status != http.StatusOK {
		t.Fatalf("QA_PASS failed: %d %s", status, msg)
	}

	// The flows above wrote through their own record instances, so the local
	// taskA still holds the status the import gave it. Reload before editing, or
	// the save would write that stale status back over `done`.
	reloaded, err := app.FindRecordById("tasks", taskA.Id)
	if err != nil {
		t.Fatalf("reload task one: %v", err)
	}
	taskA = reloaded
	if taskA.GetString("status") != "done" {
		t.Fatalf("expected status done after QA_PASS, got %q", taskA.GetString("status"))
	}

	taskA.Set("leasedBy", "agent-alpha")
	taskA.Set("leaseExpiresAt", "2999-01-01T00:00:00Z")
	taskA.Set("proofHash", "deadbeefdeadbeef")
	taskA.Set("commitRef", "abc1234")
	if err := app.Save(taskA); err != nil {
		t.Fatalf("save execution state: %v", err)
	}

	second, err := hooks.ImportPlanBundle(app, root, planSyncTestPlanID)
	if err != nil {
		t.Fatalf("second import failed: %v", err)
	}
	if second.Created != 0 || second.Updated != 0 || second.Skipped != 2 {
		t.Fatalf("second import counts = created:%d updated:%d skipped:%d, want 0/0/2", second.Created, second.Updated, second.Skipped)
	}
	if len(second.Errors) != 0 {
		t.Fatalf("second import reported errors: %v", second.Errors)
	}

	after := planSyncTasks(t, app, first.Project)
	if len(after) != 2 {
		t.Fatalf("second import duplicated tasks: %d records", len(after))
	}

	reloadedA, err := app.FindRecordById("tasks", taskA.Id)
	if err != nil {
		t.Fatalf("reload task one: %v", err)
	}
	if reloadedA.GetString("status") != "done" || reloadedA.GetString("leasedBy") != "agent-alpha" ||
		reloadedA.GetString("leaseExpiresAt") != "2999-01-01T00:00:00Z" ||
		reloadedA.GetString("proofHash") != "deadbeefdeadbeef" || reloadedA.GetString("commitRef") != "abc1234" {
		t.Fatalf("re-import overwrote execution state: status=%q leasedBy=%q leaseExpiresAt=%q proofHash=%q commitRef=%q",
			reloadedA.GetString("status"), reloadedA.GetString("leasedBy"), reloadedA.GetString("leaseExpiresAt"),
			reloadedA.GetString("proofHash"), reloadedA.GetString("commitRef"))
	}

	reloadedB, err := app.FindRecordById("tasks", taskB.Id)
	if err != nil {
		t.Fatalf("reload task two: %v", err)
	}
	if reloadedB.GetString("content") != humanBody {
		t.Fatalf("re-import changed the human-written body:\n got %q\nwant %q", reloadedB.GetString("content"), humanBody)
	}
	if strings.Contains(reloadedB.GetString("content"), "plan-bundle-projection") {
		t.Fatalf("task body carries a projection marker: %s", reloadedB.GetString("content"))
	}

	if afterDigest := planSyncFileDigest(t, wavePath); afterDigest != beforeDigest {
		t.Fatalf("import modified the plan bundle: %s != %s", afterDigest, beforeDigest)
	}

	// An edited bundle refreshes projection fields only.
	revised := strings.Replace(planSyncTestWave, "Fixture task one", "Fixture task one (revised)", 1)
	if err := os.WriteFile(wavePath, []byte(revised), 0o644); err != nil {
		t.Fatalf("rewrite fixture wave: %v", err)
	}
	third, err := hooks.ImportPlanBundle(app, root, planSyncTestPlanID)
	if err != nil {
		t.Fatalf("third import failed: %v", err)
	}
	if third.Created != 0 || third.Updated != 1 || third.Skipped != 1 {
		t.Fatalf("third import counts = created:%d updated:%d skipped:%d, want 0/1/1", third.Created, third.Updated, third.Skipped)
	}

	revisedA, err := app.FindRecordById("tasks", taskA.Id)
	if err != nil {
		t.Fatalf("reload revised task one: %v", err)
	}
	if revisedA.GetString("title") != "Fixture task one (revised)" {
		t.Fatalf("expected refreshed title, got %q", revisedA.GetString("title"))
	}
	if revisedA.GetString("status") != "done" || revisedA.GetString("proofHash") != "deadbeefdeadbeef" {
		t.Fatalf("projection refresh clobbered execution state: status=%q proofHash=%q",
			revisedA.GetString("status"), revisedA.GetString("proofHash"))
	}

	if _, err := hooks.ImportPlanBundle(app, root, "missing-plan-bundle"); err == nil {
		t.Fatal("expected an error for a plan id without a bundle")
	}

	t.Run("legacy envelope adoption", func(t *testing.T) {
		legacyApp := setupMigratedTestApp(t)
		defer legacyApp.Cleanup()

		project := planSyncLegacyProject(t, legacyApp)
		body := `{"marker":"plan-bundle-projection","planId":"` + planSyncTestPlanID +
			`","wave":"W1","urn":"` + planSyncTestURNA + `"}`
		legacy := planSyncLegacyTask(t, legacyApp, project.Id, body)

		adopted, err := hooks.ImportPlanBundle(legacyApp, root, planSyncTestPlanID)
		if err != nil {
			t.Fatalf("import over a legacy projection: %v", err)
		}
		if adopted.Created != 1 || adopted.Updated != 1 || adopted.Skipped != 0 {
			t.Fatalf("adoption counts = created:%d updated:%d skipped:%d, want 1/1/0",
				adopted.Created, adopted.Updated, adopted.Skipped)
		}
		if len(adopted.Errors) != 0 {
			t.Fatalf("adoption reported errors: %v", adopted.Errors)
		}

		reloaded, err := legacyApp.FindRecordById("tasks", legacy.Id)
		if err != nil {
			t.Fatalf("reload adopted task: %v", err)
		}
		if reloaded.GetString("urn") != planSyncTestURNA || reloaded.GetString("planId") != planSyncTestPlanID {
			t.Fatalf("legacy projection was not adopted into the columns: urn=%q planId=%q",
				reloaded.GetString("urn"), reloaded.GetString("planId"))
		}
		if reloaded.GetString("content") != body {
			t.Fatalf("adoption rewrote the legacy body:\n got %q\nwant %q", reloaded.GetString("content"), body)
		}
		if got := len(planSyncTasks(t, legacyApp, project.Id)); got != 2 {
			t.Fatalf("expected the adopted task to be reused instead of duplicated, got %d tasks", got)
		}
	})

	t.Run("real workspace bundle", func(t *testing.T) {
		workspaceRoot, ok := planSyncWorkspaceRoot()
		if !ok {
			t.Skip("workspace .plan bundle is not available next to the app")
		}
		const realPlanID = "doodlebook-execution-plane-v1"

		realApp := setupMigratedTestApp(t)
		defer realApp.Cleanup()

		loaded, err := hooks.ImportPlanBundle(realApp, workspaceRoot, realPlanID)
		if err != nil {
			t.Fatalf("import workspace plan bundle: %v", err)
		}
		if loaded.Created == 0 {
			t.Fatalf("expected the workspace bundle to project at least one task, got %+v", loaded)
		}
		if len(loaded.Errors) != 0 {
			t.Fatalf("workspace bundle reported errors: %v", loaded.Errors)
		}
		t.Logf("first import: created=%d updated=%d skipped=%d errors=%d", loaded.Created, loaded.Updated, loaded.Skipped, len(loaded.Errors))

		// Real bundle URNs are longer than any fixture: prove the urn column holds them.
		for _, rec := range planSyncTasks(t, realApp, loaded.Project) {
			if strings.TrimSpace(rec.GetString("urn")) == "" {
				t.Fatalf("projected task %s has an empty urn column", rec.Id)
			}
			if got := rec.GetString("evidenceRef"); got == "" {
				t.Fatalf("projected task %s has an empty evidenceRef column", rec.Id)
			}
		}

		repeated, err := hooks.ImportPlanBundle(realApp, workspaceRoot, realPlanID)
		if err != nil {
			t.Fatalf("re-import workspace plan bundle: %v", err)
		}
		if repeated.Created != 0 || repeated.Updated != 0 || repeated.Skipped != loaded.Created {
			t.Fatalf("re-import counts = created:%d updated:%d skipped:%d, want 0/0/%d",
				repeated.Created, repeated.Updated, repeated.Skipped, loaded.Created)
		}
		if got := len(planSyncTasks(t, realApp, loaded.Project)); got != loaded.Created {
			t.Fatalf("re-import left %d tasks, want %d", got, loaded.Created)
		}
		t.Logf("second import: created=%d updated=%d skipped=%d errors=%d", repeated.Created, repeated.Updated, repeated.Skipped, len(repeated.Errors))
	})
}

// planSyncLegacyProject creates the container project for a legacy-record subtest.
func planSyncLegacyProject(t *testing.T, app core.App) *core.Record {
	t.Helper()

	collection, err := app.FindCollectionByNameOrId("projects")
	if err != nil {
		t.Fatalf("find projects collection: %v", err)
	}
	project := core.NewRecord(collection)
	project.Set("name", planSyncTestPlanID)
	project.Set("title", "Plan sync fixture")
	project.Set("accentColor", "#7445FF")
	if err := app.Save(project); err != nil {
		t.Fatalf("create fixture project: %v", err)
	}
	return project
}

// planSyncLegacyTask writes a record shaped like the retired content envelope.
func planSyncLegacyTask(t *testing.T, app core.App, projectID, body string) *core.Record {
	t.Helper()

	collection, err := app.FindCollectionByNameOrId("tasks")
	if err != nil {
		t.Fatalf("find tasks collection: %v", err)
	}
	user := planSyncTestUser(t, app)
	rec := core.NewRecord(collection)
	rec.Set("project", projectID)
	rec.Set("author", user.Id)
	rec.Set("type", "task")
	rec.Set("status", "todo")
	rec.Set("priority", "medium")
	rec.Set("title", "Legacy projected task")
	rec.Set("content", body)
	if err := app.Save(rec); err != nil {
		t.Fatalf("save legacy task: %v", err)
	}
	return rec
}

func TestPlanSyncRBAC(t *testing.T) {
	root := writePlanSyncFixture(t)

	previous, hadPrevious := os.LookupEnv("DOODLEBOOK_PLAN_ROOT")
	if err := os.Setenv("DOODLEBOOK_PLAN_ROOT", root); err != nil {
		t.Fatalf("set DOODLEBOOK_PLAN_ROOT: %v", err)
	}
	defer func() {
		if hadPrevious {
			_ = os.Setenv("DOODLEBOOK_PLAN_ROOT", previous)
			return
		}
		_ = os.Unsetenv("DOODLEBOOK_PLAN_ROOT")
	}()

	body := `{"planId":"` + planSyncTestPlanID + `"}`
	scenarios := []tests.ApiScenario{
		{
			Name:           "non-admin cannot sync a plan bundle",
			Method:         http.MethodPost,
			URL:            "/api/agents/plan/sync",
			Body:           strings.NewReader(body),
			Headers:        map[string]string{"Authorization": getAuthToken(t, "users", "regular1@example.com")},
			TestAppFactory: setupMigratedTestApp,
			ExpectedStatus: 403,
			ExpectedContent: []string{
				`"status":403`,
			},
		},
		{
			Name:           "admin syncs a plan bundle",
			Method:         http.MethodPost,
			URL:            "/api/agents/plan/sync",
			Body:           strings.NewReader(body),
			Headers:        map[string]string{"Authorization": getAuthToken(t, "users", "test@example.com")},
			TestAppFactory: setupMigratedTestApp,
			ExpectedStatus: 200,
			ExpectedContent: []string{
				`"created":2`,
				`"updated":0`,
				`"skipped":0`,
				planSyncTestPlanID,
			},
		},
	}

	for _, scenario := range scenarios {
		scenario.Test(t)
	}
}

// planSyncWorkspaceRoot walks up from the working directory until it finds the
// monorepo .plan tree, so the real bundle can be exercised when it is present.
func planSyncWorkspaceRoot() (string, bool) {
	dir, err := os.Getwd()
	if err != nil {
		return "", false
	}
	for {
		if info, err := os.Stat(filepath.Join(dir, ".plan", "doodlebook-execution-plane-v1", "manifest.json")); err == nil && !info.IsDir() {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}
