package doodlebook

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"doodlebook/hooks"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// completeTaskThroughQA walks the real contract — claim, proof, independent
// verdict — and returns the reloaded record. A plan-bound task only reaches
// `done` through `QA_PASS`, so tests must not write the status directly; the
// state machine hook would park it back in `review`. The reload matters because
// each step re-fetches its own record instance, leaving the caller's copy stale.
func completeTaskThroughQA(t testing.TB, app core.App, taskID, worker, reviewer string) *core.Record {
	t.Helper()
	if _, status, msg := hooks.ClaimAgentTask(app, taskID, worker, nil, 300); status != http.StatusOK {
		t.Fatalf("claim failed: %d %s", status, msg)
	}
	if _, _, status, msg := hooks.SubmitAgentProof(app, hooks.ProofInput{
		TaskID:   taskID,
		Agent:    worker,
		Commands: []hooks.StoredCommand{{Cmd: "go -C mw-core/apps/doodlebook test ./... -count=1", ExitCode: 0}},
	}); status != http.StatusOK {
		t.Fatalf("submit proof failed: %d %s", status, msg)
	}
	if _, status, msg := hooks.ReviewAgentTask(app, hooks.ReviewInput{
		TaskID: taskID, Reviewer: reviewer, Verdict: "QA_PASS",
	}); status != http.StatusOK {
		t.Fatalf("QA_PASS failed: %d %s", status, msg)
	}
	reloaded, err := app.FindRecordById("tasks", taskID)
	if err != nil {
		t.Fatalf("reload task %s: %v", taskID, err)
	}
	return reloaded
}

func TestReviewPassCompletesAndFailRetries(t *testing.T) {
	app := setupMigratedTestApp(t)
	defer app.Cleanup()

	passTask := seedControlPlaneTask(t, app, "RP1")
	if _, status, msg := hooks.ClaimAgentTask(app, passTask.Id, "agent-a", nil, 300); status != http.StatusOK {
		t.Fatalf("claim failed: %d %s", status, msg)
	}
	if _, _, status, msg := hooks.SubmitAgentProof(app, hooks.ProofInput{
		TaskID: passTask.Id,
		Agent:  "agent-a",
		Commands: []hooks.StoredCommand{
			{Cmd: "go test ./... -count=1", ExitCode: 0},
			{Cmd: "node tools/doctor.mjs", ExitCode: 0},
		},
		DiffFiles: []string{"hooks/agent_review.go"},
		AcceptanceState: []hooks.StoredCriterion{
			{Criterion: "doctor exits 0", Satisfied: true},
		},
	}); status != http.StatusOK {
		t.Fatalf("submit proof failed: %d %s", status, msg)
	}

	// Worker may not rule on their own work.
	if _, status, msg := hooks.ReviewAgentTask(app, hooks.ReviewInput{
		TaskID: passTask.Id, Reviewer: "agent-a", Verdict: "QA_PASS",
	}); status != http.StatusForbidden || !strings.Contains(msg, "reviewer must differ") {
		t.Fatalf("expected self-approval rejected, got %d %s", status, msg)
	}

	// A second reviewer passes it; the task completes.
	if _, status, msg := hooks.ReviewAgentTask(app, hooks.ReviewInput{
		TaskID: passTask.Id, Reviewer: "reviewer-b", Verdict: "QA_PASS",
	}); status != http.StatusOK {
		t.Fatalf("QA_PASS failed: %d %s", status, msg)
	}
	done, err := app.FindRecordById("tasks", passTask.Id)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if done.GetString("status") != "done" {
		t.Fatalf("expected status done after QA_PASS, got %q", done.GetString("status"))
	}
	// The verdict lives on the append-only review record, not on the task.
	review, err := app.FindFirstRecordByFilter("taskReviews", "task = '"+passTask.Id+"'")
	if err != nil {
		t.Fatalf("load review: %v", err)
	}
	if review.GetString("verdict") != "QA_PASS" || review.GetString("reviewerAgent") != "reviewer-b" {
		t.Fatalf("expected QA_PASS by reviewer-b, got %q by %q",
			review.GetString("verdict"), review.GetString("reviewerAgent"))
	}

	// A failing verdict keeps the task open and counts the retry.
	failTask := seedControlPlaneTask(t, app, "RP2")
	if _, status, msg := hooks.ClaimAgentTask(app, failTask.Id, "agent-a", nil, 300); status != http.StatusOK {
		t.Fatalf("claim failed: %d %s", status, msg)
	}
	if _, _, status, msg := hooks.SubmitAgentProof(app, hooks.ProofInput{
		TaskID: failTask.Id, Agent: "agent-a",
		Commands: []hooks.StoredCommand{{Cmd: "go test ./... -count=1", ExitCode: 1}},
	}); status != http.StatusOK {
		t.Fatalf("submit proof failed: %d %s", status, msg)
	}
	if _, status, msg := hooks.ReviewAgentTask(app, hooks.ReviewInput{
		TaskID: failTask.Id, Reviewer: "reviewer-b", Verdict: "QA_FAIL", Notes: "gate red",
	}); status != http.StatusOK {
		t.Fatalf("QA_FAIL failed: %d %s", status, msg)
	}
	retried, err := app.FindRecordById("tasks", failTask.Id)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	// QA_FAIL hands the task back to the worker: it stays open and counts the
	// attempt, so a third failure escalates to `blocked` instead of looping.
	if retried.GetString("status") != "in_progress" || retried.GetInt("attempts") != 1 {
		t.Fatalf("expected retriable task with 1 attempt, got %q/%d",
			retried.GetString("status"), retried.GetInt("attempts"))
	}
}

// TestStateGateBlocksDoneWithoutQAPass pins the last bypass: writing `done`
// directly (or via `fixes #N` / merge) must not complete a plan-bound task.
func TestStateGateBlocksDoneWithoutQAPass(t *testing.T) {
	app := setupMigratedTestApp(t)
	defer app.Cleanup()
	task := seedControlPlaneTask(t, app, "SG1")
	task.Set("status", "done")
	if err := app.Save(task); err != nil {
		t.Fatalf("save must be rejected: %v", err)
	}
	reloaded, err := app.FindRecordById("tasks", task.Id)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.GetString("status") == "done" {
		t.Fatalf("plan-bound task reached done without QA_PASS")
	}
	if reloaded.GetString("status") != "review" {
		t.Fatalf("expected demotion to review, got %q", reloaded.GetString("status"))
	}
}

// TestProofJSONIsContractShaped keeps the persisted proof identical to
// `contracts/ecosystem/v1/proof.schema.json`.
func TestProofJSONIsContractShaped(t *testing.T) {
	app := setupMigratedTestApp(t)
	defer app.Cleanup()
	task := seedControlPlaneTask(t, app, "SH1")
	if _, status, msg := hooks.ClaimAgentTask(app, task.Id, "agent-a", nil, 300); status != http.StatusOK {
		t.Fatalf("claim failed: %d %s", status, msg)
	}
	rec, proof, status, msg := hooks.SubmitAgentProof(app, hooks.ProofInput{
		TaskID: task.Id, Agent: "agent-a", Commands: []hooks.StoredCommand{{Cmd: "go vet ./...", ExitCode: 0}},
	})
	if status != http.StatusOK {
		t.Fatalf("submit proof failed: %d %s", status, msg)
	}

	// Rebuild the contract document from the stored columns and re-hash it: the
	// result must equal the hash written at submit time, otherwise a proof could
	// be edited after the fact without detection.
	rebuilt := hooks.SchemaProofFromRecord(rec)
	raw, err := json.Marshal(&rebuilt)
	if err != nil {
		t.Fatalf("marshal proof: %v", err)
	}
	var asJSON map[string]any
	if err := json.Unmarshal(raw, &asJSON); err != nil {
		t.Fatalf("round trip: %v", err)
	}
	for _, key := range []string{
		"task_urn", "commands", "diff_files", "acceptance_criteria_state",
		"verified_at", "agent_runtime",
	} {
		if _, ok := asJSON[key]; !ok {
			t.Fatalf("proof missing contract key %s: %v", key, asJSON)
		}
	}
	stored := rec.GetString("envelopeSha256")
	if hooks.EnvelopeHash(rebuilt) != stored || stored != proof.EnvelopeSHA256 {
		t.Fatalf("envelope hash drift: rebuilt=%s stored=%s proof=%s",
			hooks.EnvelopeHash(rebuilt), stored, proof.EnvelopeSHA256)
	}
	if len(stored) != 64 {
		t.Fatalf("envelopeSha256 is not a sha256 digest: %q", stored)
	}
	if rebuilt.TaskURN != controlPlaneURN("SH1") {
		t.Fatalf("proof not stamped with task urn: %q", rebuilt.TaskURN)
	}
}
