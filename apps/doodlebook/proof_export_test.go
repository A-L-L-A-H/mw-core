package doodlebook

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"doodlebook/hooks"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
)

const (
	testProofPlanID  = "doodlebook-execution-plane-v1"
	testProofWaveID  = "W3"
	testProofCode    = "V1"
	testProofProject = "kbsa9ch7hwyx0ck"
	testProofAuthor  = "hfbbr4l156nrcrm"
	testProofAgent   = "agent-alpha"
	testProofCmd     = `go -C mw-core/apps/doodlebook test ./ -run "TestProofExport|TestLeaseProofGate" -count=1`
	testProofCommit  = "abc1234deadbeef"
)

// seedTestPlanBundle writes a real .plan bundle into a temp dir and returns the
// plan root the exporter must resolve proofs from.
func seedTestPlanBundle(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	waveDir := filepath.Join(root, ".plan", testProofPlanID, "waves")
	if err := os.MkdirAll(waveDir, 0o755); err != nil {
		t.Fatalf("create wave dir: %v", err)
	}

	wave := map[string]any{
		"schema_version": "1.0.0",
		"plan_id":        testProofPlanID,
		"wave_id":        testProofWaveID,
		"tasks": []map[string]any{
			{
				"urn":   testPlanTaskURN(),
				"code":  testProofCode,
				"kind":  "task",
				"title": "Export TaskOS-compatible proof on task completion",
				"verification": map[string]any{
					"commands": []map[string]any{
						{"cmd": testProofCmd, "expected_exit_code": 0},
					},
					"acceptance_criteria": []string{
						"Exported proof contains task_urn, commands with exit codes, diff_files, acceptance_criteria_state and commit_sha",
						"verifyExit != 0 produces no proof file and returns 400",
						"A second completion with a different output refuses to overwrite the first proof",
					},
				},
			},
		},
	}

	raw, err := json.MarshalIndent(wave, "", "  ")
	if err != nil {
		t.Fatalf("marshal wave bundle: %v", err)
	}
	if err := os.WriteFile(filepath.Join(waveDir, testProofWaveID+".json"), raw, 0o644); err != nil {
		t.Fatalf("write wave bundle: %v", err)
	}

	return root
}

func testPlanTaskURN() string {
	return "urn:mw:work:A-L-L-A-H/ecosystem-control:" + testProofPlanID + ":" + testProofWaveID + "/" + testProofCode
}

func testProofFilePath(planRoot string) string {
	return filepath.Join(planRoot, ".plan", testProofPlanID, "evidence", testProofCode+".evidence.json")
}

// seedProofTask creates a real tasks record in the test app and returns it.
func seedProofTask(t testing.TB, app core.App, title string) *core.Record {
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
	task.Set("title", title)
	task.Set("wave", testProofWaveID)
	if err := app.Save(task); err != nil {
		t.Fatalf("save task: %v", err)
	}
	return task
}

func TestProofExport(t *testing.T) {
	planRoot := seedTestPlanBundle(t)
	t.Setenv(hooks.ProofPlanRootEnv, planRoot)

	app := setupMigratedTestApp(t)
	defer app.Cleanup()

	task := seedProofTask(t, app, "Wave3 Task V1")
	if _, status, msg := hooks.ClaimAgentTask(app, task.Id, testProofAgent, nil, 300); status != http.StatusOK {
		t.Fatalf("claim failed: %d %s", status, msg)
	}

	proofPath := testProofFilePath(planRoot)
	if _, err := os.Stat(proofPath); !os.IsNotExist(err) {
		t.Fatalf("proof must not exist before completion, stat err: %v", err)
	}

	diffFiles := []string{"mw-core/apps/doodlebook/hooks/proof_export.go"}
	ctx := hooks.ProofContext{PlanID: testProofPlanID, TaskCode: testProofCode, DiffFiles: diffFiles}

	rec, status, msg := hooks.CompleteAgentTaskWithProof(app, task.Id, testProofAgent, 0, "go test ok", testProofCommit, ctx)
	if status != http.StatusOK {
		t.Fatalf("completion failed: %d %s", status, msg)
	}
	if rec.GetString("status") != "done" {
		t.Fatalf("expected status done, got %q", rec.GetString("status"))
	}
	proofHash := rec.GetString("proofHash")
	if proofHash == "" {
		t.Fatal("expected a proof hash on the completed task")
	}

	firstRaw, err := os.ReadFile(proofPath)
	if err != nil {
		t.Fatalf("expected proof file %q: %v", proofPath, err)
	}
	t.Logf("proof file written: %s", proofPath)

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(firstRaw, &fields); err != nil {
		t.Fatalf("proof file is not valid JSON: %v", err)
	}
	for _, key := range []string{
		"task_urn", "agent", "commands", "diff_files",
		"acceptance_criteria_state", "commit_sha", "proof_hash", "recorded_at",
	} {
		if _, ok := fields[key]; !ok {
			t.Fatalf("proof is missing required key %q, got %s", key, string(firstRaw))
		}
	}

	var proof hooks.TaskProof
	if err := json.Unmarshal(firstRaw, &proof); err != nil {
		t.Fatalf("decode typed proof: %v", err)
	}
	if proof.TaskURN != testPlanTaskURN() {
		t.Fatalf("expected bundle urn %q, got %q", testPlanTaskURN(), proof.TaskURN)
	}
	if proof.Agent != testProofAgent {
		t.Fatalf("expected agent %q, got %q", testProofAgent, proof.Agent)
	}
	if len(proof.Commands) != 1 || proof.Commands[0].Cmd != testProofCmd || proof.Commands[0].ExitCode != 0 {
		t.Fatalf("unexpected commands in proof: %+v", proof.Commands)
	}
	if len(proof.DiffFiles) != len(diffFiles) || proof.DiffFiles[0] != diffFiles[0] {
		t.Fatalf("unexpected diff_files in proof: %+v", proof.DiffFiles)
	}
	if len(proof.AcceptanceCriteriaState) != 3 {
		t.Fatalf("expected 3 acceptance criteria, got %+v", proof.AcceptanceCriteriaState)
	}
	for _, c := range proof.AcceptanceCriteriaState {
		if !c.Met {
			t.Fatalf("expected criterion to be met on verifyExit=0: %+v", c)
		}
	}
	if proof.CommitSHA == nil || *proof.CommitSHA != testProofCommit {
		t.Fatalf("expected commit_sha %q, got %v", testProofCommit, proof.CommitSHA)
	}
	if proof.ProofHash != proofHash {
		t.Fatalf("proof_hash %q does not match task proofHash %q", proof.ProofHash, proofHash)
	}
	if _, err := time.Parse(time.RFC3339, proof.RecordedAt); err != nil {
		t.Fatalf("recorded_at %q is not RFC3339: %v", proof.RecordedAt, err)
	}

	// commit_sha is null, not empty, when the completion has no commit
	if _, _, err := hooks.WriteTaskProof(rec, testProofAgent, 0, "", proofHash, hooks.ProofContext{PlanID: testProofPlanID, TaskCode: "V2"}); err != nil {
		t.Fatalf("export proof without commit: %v", err)
	}
	noCommitRaw, err := os.ReadFile(filepath.Join(planRoot, ".plan", testProofPlanID, "evidence", "V2.evidence.json"))
	if err != nil {
		t.Fatalf("read proof without commit: %v", err)
	}
	var noCommit struct {
		CommitSHA json.RawMessage `json:"commit_sha"`
	}
	if err := json.Unmarshal(noCommitRaw, &noCommit); err != nil {
		t.Fatalf("decode proof without commit: %v", err)
	}
	if string(noCommit.CommitSHA) != "null" {
		t.Fatalf("expected commit_sha null when absent, got %s", noCommit.CommitSHA)
	}

	// a task projected from a plan bundle carries only its urn: plan id and task
	// code must be derived from it, without any client-supplied plan context
	col, err := app.FindCollectionByNameOrId("tasks")
	if err != nil {
		t.Fatalf("missing tasks collection: %v", err)
	}
	projected := core.NewRecord(col)
	projectedURN := "urn:mw:work:A-L-L-A-H/ecosystem-control:" + testProofPlanID + ":" + testProofWaveID + "/V9"
	projected.Set("urn", projectedURN)
	if _, _, err := hooks.WriteTaskProof(projected, testProofAgent, 0, "", proofHash, hooks.ProofContext{PlanRoot: planRoot}); err != nil {
		t.Fatalf("export proof from urn only: %v", err)
	}
	fromURN, err := os.ReadFile(filepath.Join(planRoot, ".plan", testProofPlanID, "evidence", "V9.evidence.json"))
	if err != nil {
		t.Fatalf("expected proof derived from the task urn: %v", err)
	}
	var urnProof hooks.TaskProof
	if err := json.Unmarshal(fromURN, &urnProof); err != nil {
		t.Fatalf("decode urn-derived proof: %v", err)
	}
	if urnProof.PlanID != testProofPlanID || urnProof.TaskCode != "V9" || urnProof.TaskURN != projectedURN {
		t.Fatalf("urn-derived plan context is wrong: %+v", urnProof)
	}

	// the proof hash must be the one the Merkle episode already chained for the task
	brain, err := hooks.RecallAgentBrain(app, "proof", 10)
	if err != nil {
		t.Fatalf("brain recall: %v", err)
	}
	episodes, ok := brain["episodes"].([]map[string]any)
	if !ok || len(episodes) == 0 {
		t.Fatalf("expected a proof episode, got %+v", brain["episodes"])
	}
	found := false
	for _, ep := range episodes {
		if ep["taskId"] == task.Id && strings.Contains(ep["summary"].(string), proofHash[:12]) {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected a proof episode chained to %q, got %+v", proofHash[:12], episodes)
	}

	// same proof again -> idempotent 200, file unchanged
	if _, status, msg := hooks.CompleteAgentTaskWithProof(app, task.Id, testProofAgent, 0, "go test ok", testProofCommit, ctx); status != http.StatusOK {
		t.Fatalf("idempotent completion failed: %d %s", status, msg)
	}
	secondRaw, err := os.ReadFile(proofPath)
	if err != nil {
		t.Fatalf("read proof after idempotent completion: %v", err)
	}
	if string(secondRaw) != string(firstRaw) {
		t.Fatalf("idempotent completion rewrote the proof:\nfirst: %s\nsecond: %s", firstRaw, secondRaw)
	}

	// different verification output -> different hash -> refused, original file untouched
	if _, status, msg := hooks.CompleteAgentTaskWithProof(app, task.Id, testProofAgent, 0, "go test FAILED", testProofCommit, ctx); status != http.StatusConflict {
		t.Fatalf("expected 409 on conflicting completion, got %d %s", status, msg)
	}
	thirdRaw, err := os.ReadFile(proofPath)
	if err != nil {
		t.Fatalf("read proof after refused completion: %v", err)
	}
	if string(thirdRaw) != string(firstRaw) {
		t.Fatalf("refused completion overwrote the proof:\nfirst: %s\nthird: %s", firstRaw, thirdRaw)
	}
	after, err := app.FindRecordById("tasks", task.Id)
	if err != nil {
		t.Fatal(err)
	}
	if after.GetString("proofHash") != proofHash {
		t.Fatalf("refused completion changed the recorded proof hash: %q -> %q", proofHash, after.GetString("proofHash"))
	}

	// no plan id/code may never escape .plan/<plan-id>/evidence/
	if _, err := hooks.ProofEvidencePath(planRoot, testProofPlanID, "../../escape"); err == nil {
		t.Fatal("expected a traversal task code to be rejected")
	}
	if _, err := hooks.ProofEvidencePath(planRoot, "../escape", testProofCode); err == nil {
		t.Fatal("expected a traversal plan id to be rejected")
	}

	escaping := seedProofTask(t, app, "Wave3 Task V1 escaping")
	if _, status, msg := hooks.ClaimAgentTask(app, escaping.Id, testProofAgent, nil, 300); status != http.StatusOK {
		t.Fatalf("claim escaping task: %d %s", status, msg)
	}
	if _, status, _ := hooks.CompleteAgentTaskWithProof(app, escaping.Id, testProofAgent, 0, "ok", testProofCommit, hooks.ProofContext{
		PlanID:   testProofPlanID,
		TaskCode: "../escape",
	}); status == http.StatusOK {
		t.Fatal("expected completion with a traversal task code to be refused")
	}
	if _, err := os.Stat(filepath.Join(planRoot, ".plan", testProofPlanID, "escape.evidence.json")); !os.IsNotExist(err) {
		t.Fatalf("proof escaped the evidence dir, stat err: %v", err)
	}
	escaped, err := app.FindRecordById("tasks", escaping.Id)
	if err != nil {
		t.Fatal(err)
	}
	if escaped.GetString("status") == "done" {
		t.Fatal("task must not be completed when its proof cannot be written")
	}
}

func TestLeaseProofGate(t *testing.T) {
	planRoot := seedTestPlanBundle(t)
	t.Setenv(hooks.ProofPlanRootEnv, planRoot)

	token := getAuthToken(t, "users", "test@example.com")
	proofPath := testProofFilePath(planRoot)

	// verifyExit != 0 -> HTTP 400, no proof file, task still not completed
	var rejectedApp *tests.TestApp
	rejectedTaskID := ""
	(&tests.ApiScenario{
		Name:   "completion with failing verification is rejected and writes no proof",
		Method: http.MethodPost,
		URL:    "/api/agents/complete",
		Body:   newLazyJSONBody(func() string { return completionBody(rejectedTaskID, 1, "go test FAILED") }),
		Headers: map[string]string{
			"Authorization": token,
		},
		TestAppFactory: func(tb testing.TB) *tests.TestApp {
			a := setupMigratedTestApp(tb)
			task := seedProofTask(tb, a, "Wave3 Task V1 failing verify")
			rejectedTaskID = task.Id
			if _, status, msg := hooks.ClaimAgentTask(a, task.Id, testProofAgent, nil, 300); status != http.StatusOK {
				tb.Fatalf("claim failed: %d %s", status, msg)
			}
			rejectedApp = a
			return a
		},
		DisableTestAppCleanup: true,
		ExpectedStatus:        http.StatusBadRequest,
		ExpectedContent:       []string{"proof gate rejected"},
	}).Test(t)
	if rejectedApp == nil || rejectedTaskID == "" {
		t.Fatal("expected the test app and its task to be created")
	}
	defer rejectedApp.Cleanup()

	if _, err := os.Stat(proofPath); !os.IsNotExist(err) {
		t.Fatalf("verifyExit=1 must not write a proof, stat err: %v", err)
	}
	rejected, err := rejectedApp.FindRecordById("tasks", rejectedTaskID)
	if err != nil {
		t.Fatal(err)
	}
	if rejected.GetString("status") == "done" || rejected.GetString("proofHash") != "" {
		t.Fatalf("verifyExit=1 must not complete the task: status=%q proofHash=%q", rejected.GetString("status"), rejected.GetString("proofHash"))
	}

	// verifyExit == 0 -> HTTP 200 and the proof file is written
	var passedApp *tests.TestApp
	passedTaskID := ""
	(&tests.ApiScenario{
		Name:   "completion with passing verification writes the proof",
		Method: http.MethodPost,
		URL:    "/api/agents/complete",
		Body:   newLazyJSONBody(func() string { return completionBody(passedTaskID, 0, "go test ok") }),
		Headers: map[string]string{
			"Authorization": token,
		},
		TestAppFactory: func(tb testing.TB) *tests.TestApp {
			a := setupMigratedTestApp(tb)
			task := seedProofTask(tb, a, "Wave3 Task V1 passing verify")
			passedTaskID = task.Id
			if _, status, msg := hooks.ClaimAgentTask(a, task.Id, testProofAgent, nil, 300); status != http.StatusOK {
				tb.Fatalf("claim failed: %d %s", status, msg)
			}
			passedApp = a
			return a
		},
		DisableTestAppCleanup: true,
		ExpectedStatus:        http.StatusOK,
		ExpectedContent:       []string{`"status":"done"`},
	}).Test(t)
	if passedApp == nil || passedTaskID == "" {
		t.Fatal("expected the test app and its task to be created")
	}
	defer passedApp.Cleanup()

	raw, err := os.ReadFile(proofPath)
	if err != nil {
		t.Fatalf("expected proof %q after a passing completion: %v", proofPath, err)
	}
	var proof hooks.TaskProof
	if err := json.Unmarshal(raw, &proof); err != nil {
		t.Fatalf("proof file is not valid JSON: %v", err)
	}
	if proof.ProofHash == "" || proof.TaskURN != testPlanTaskURN() || proof.Agent != testProofAgent {
		t.Fatalf("unexpected proof payload: %+v", proof)
	}
}

// completionBody builds the /api/agents/complete body for a task id known only at
// request time (task ids are generated by the tasks auto-increment hook).
func completionBody(taskID string, verifyExit int, verifyOutput string) string {
	return `{"taskId":"` + taskID + `","agent":"` + testProofAgent +
		`","verifyExit":` + jsonInt(verifyExit) + `,"verifyOutput":"` + verifyOutput +
		`","commitSha":"` + testProofCommit +
		`","planId":"` + testProofPlanID +
		`","taskCode":"` + testProofCode +
		`","diffFiles":["mw-core/apps/doodlebook/hooks/proof_export.go"]}`
}

func jsonInt(v int) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

// lazyJSONBody defers body construction until ApiScenario builds the request, which
// happens after the test app factory seeded the task.
type lazyJSONBody struct {
	build func() string
	r     *strings.Reader
}

func newLazyJSONBody(build func() string) *lazyJSONBody {
	return &lazyJSONBody{build: build}
}

func (b *lazyJSONBody) Read(p []byte) (int, error) {
	if b.r == nil {
		b.r = strings.NewReader(b.build())
	}
	return b.r.Read(p)
}
