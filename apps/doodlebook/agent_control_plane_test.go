package doodlebook

import (
	"net/http"
	"strings"
	"testing"

	"doodlebook/hooks"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const cpURNPrefix = "urn:mw:work:A-L-L-A-H/ecosystem-control:machine-control-plane-v1:W2"

// controlPlaneURN builds a unique plan-bound urn per task. `tasks.urn` carries a
// partial unique index, so two seeded tasks may not share one.
func controlPlaneURN(code string) string { return cpURNPrefix + "/" + code }

// seedControlPlaneTask creates a plan-bound task, which is the only shape the QA
// contract governs.
func seedControlPlaneTask(t testing.TB, app core.App, code string) *core.Record {
	t.Helper()
	col, err := app.FindCollectionByNameOrId("tasks")
	if err != nil {
		t.Fatalf("missing tasks collection: %v", err)
	}
	task := core.NewRecord(col)
	task.Set("project", testProofProject)
	task.Set("author", testProofAuthor)
	task.Set("type", "task")
	task.Set("status", "todo")
	task.Set("priority", "high")
	task.Set("title", "Control plane task "+code)
	task.Set("urn", controlPlaneURN(code))
	task.Set("code", code)
	if err := app.Save(task); err != nil {
		t.Fatalf("save task: %v", err)
	}
	return task
}

func validProofInput(taskID, agent string) hooks.ProofInput {
	return hooks.ProofInput{
		TaskID:  taskID,
		Agent:   agent,
		Commands: []hooks.StoredCommand{{Cmd: "node tools/doctor.mjs", ExitCode: 0}},
		DiffFiles: []string{"tools/doctor.mjs"},
		AcceptanceState: []hooks.StoredCriterion{
			{Criterion: "doctor exits 0", Satisfied: true},
		},
	}
}

func TestEnvelopeHashIsStableAndSensitive(t *testing.T) {
	base := hooks.SchemaProof{
		SchemaVersion:           "1.0.0",
		TaskURN:                 controlPlaneURN("T1"),
		Commands:                []hooks.StoredCommand{{Cmd: "echo hi", ExitCode: 0}},
		DiffFiles:               []string{},
		AcceptanceCriteriaState: []hooks.StoredCriterion{},
		AgentRuntime:            "agent-alpha",
		VerifiedAt:              "2026-12-10T00:00:00Z",
	}
	base.EnvelopeSHA256 = hooks.EnvelopeHash(base)

	// Recomputing with the hash present must reproduce it: the hash is excluded.
	if again := hooks.EnvelopeHash(base); again != base.EnvelopeSHA256 {
		t.Fatalf("hash not stable across recomputation: %q vs %q", again, base.EnvelopeSHA256)
	}
	if len(base.EnvelopeSHA256) != 64 {
		t.Fatalf("expected a 64-hex digest, got %q", base.EnvelopeSHA256)
	}

	// Any other field changing must change the hash.
	edited := base
	edited.TaskURN = controlPlaneURN("T1-edited")
	if hooks.EnvelopeHash(edited) == base.EnvelopeSHA256 {
		t.Fatal("changing task_urn must change the envelope hash")
	}
	edited = base
	edited.Commands = []hooks.StoredCommand{{Cmd: "echo hi", ExitCode: 1}}
	if hooks.EnvelopeHash(edited) == base.EnvelopeSHA256 {
		t.Fatal("changing an exit code must change the envelope hash")
	}
}

func TestSanitizeEventRedactsAndValidates(t *testing.T) {
	got, err := hooks.SanitizeEvent(hooks.AgentEvent{
		Kind: "gate.run", Actor: "doctor", Status: "ok", Summary: "token ghp_abcdefghijklmnopqrstuvwxyz012345",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(got.Summary, "ghp_") {
		t.Fatalf("secret not redacted: %q", got.Summary)
	}
	if !strings.Contains(got.Summary, "[redacted]") {
		t.Fatalf("expected a redaction marker, got %q", got.Summary)
	}

	if _, err := hooks.SanitizeEvent(hooks.AgentEvent{Kind: "made.up", Actor: "a", Status: "ok", Summary: "s"}); err == nil {
		t.Fatal("an unknown kind must be rejected")
	}
	if _, err := hooks.SanitizeEvent(hooks.AgentEvent{Kind: "gate.run", Actor: "a", Status: "green", Summary: "s"}); err == nil {
		t.Fatal("an unknown status must be rejected")
	}
	if _, err := hooks.SanitizeEvent(hooks.AgentEvent{Kind: "gate.run", Actor: "", Status: "ok", Summary: "s"}); err == nil {
		t.Fatal("an empty actor must be rejected")
	}
}

func TestScopeViolation(t *testing.T) {
	app := setupMigratedTestApp(t)
	defer app.Cleanup()

	task := seedControlPlaneTask(t, app, "S1")
	task.Set("governance", `{"owner_files":["tools/*.mjs"]}`)
	if err := app.Save(task); err != nil {
		t.Fatalf("set governance: %v", err)
	}

	if off := hooks.ScopeViolation(task.GetString("governance"), []string{"tools/doctor.mjs"}); off != "" {
		t.Fatalf("in-scope path reported as a violation: %q", off)
	}
	if off := hooks.ScopeViolation(task.GetString("governance"), []string{"mw-core/apps/doodlebook/hooks/tasks.go"}); off == "" {
		t.Fatal("an out-of-scope path must be reported")
	}

	// A task with no declared scope enforces nothing rather than everything.
	bare := seedControlPlaneTask(t, app, "S2")
	if off := hooks.ScopeViolation(bare.GetString("governance"), []string{"anything/at/all.go"}); off != "" {
		t.Fatalf("a task with no owner_files must not enforce scope, got %q", off)
	}
}

func TestSubmitProofParksTaskInReviewNotDone(t *testing.T) {
	app := setupMigratedTestApp(t)
	defer app.Cleanup()

	task := seedControlPlaneTask(t, app, "T1")
	if _, status, msg := hooks.ClaimAgentTask(app, task.Id, "worker-a", nil, 300); status != http.StatusOK {
		t.Fatalf("claim failed: %d %s", status, msg)
	}

	rec, _, status, msg := hooks.SubmitAgentProof(app, validProofInput(task.Id, "worker-a"))
	if status != http.StatusOK {
		t.Fatalf("submit-proof failed: %d %s", status, msg)
	}
	if rec.GetString("envelopeSha256") == "" {
		t.Fatal("proof must carry an envelope hash")
	}

	reloaded, err := app.FindRecordById("tasks", task.Id)
	if err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if reloaded.GetString("status") != "review" {
		t.Fatalf("a submitted proof must park the task in review, got %q", reloaded.GetString("status"))
	}
}

func TestReviewRejectsSelfApproval(t *testing.T) {
	app := setupMigratedTestApp(t)
	defer app.Cleanup()

	task := seedControlPlaneTask(t, app, "T2")
	if _, status, msg := hooks.ClaimAgentTask(app, task.Id, "worker-a", nil, 300); status != http.StatusOK {
		t.Fatalf("claim failed: %d %s", status, msg)
	}
	if _, _, status, msg := hooks.SubmitAgentProof(app, validProofInput(task.Id, "worker-a")); status != http.StatusOK {
		t.Fatalf("submit-proof failed: %d %s", status, msg)
	}

	_, status, msg := hooks.ReviewAgentTask(app, hooks.ReviewInput{
		TaskID: task.Id, Reviewer: "worker-a", Verdict: "QA_PASS",
	})
	if status != http.StatusForbidden {
		t.Fatalf("self-approval must be refused with 403, got %d (%s)", status, msg)
	}

	reloaded, err := app.FindRecordById("tasks", task.Id)
	if err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if reloaded.GetString("status") == "done" {
		t.Fatal("a refused review must not complete the task")
	}
}
