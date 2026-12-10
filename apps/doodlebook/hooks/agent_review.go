package hooks

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// maxQAFails before a task escalates instead of looping back to the worker.
const maxQAFails = 2

// ReviewInput is the body of POST /api/agents/review.
type ReviewInput struct {
	TaskID       string         `json:"taskId"`
	Reviewer     string         `json:"reviewer"`
	Verdict      string         `json:"verdict"`
	GateResults  map[string]any `json:"gateResults"`
	ProofSHA256  string         `json:"proofSha256"`
	ResidualRisk []string       `json:"residualRisk"`
	Advisory     []string       `json:"advisory"`
	Notes        string         `json:"notes"`
	Withdraws    string         `json:"withdraws"`
}

var validVerdicts = map[string]bool{"QA_PASS": true, "QA_FAIL": true, "QA_ESCALATE": true}

// latestProof returns the newest proof for a task urn, or nil.
func latestProof(app core.App, urn string) *core.Record {
	recs, err := app.FindRecordsByFilter("taskProofs", "taskUrn = {:u}", "-created", 1, 0, dbx.Params{"u": urn})
	if err != nil || len(recs) == 0 {
		return nil
	}
	return recs[0]
}

// hasQAPass reports whether an independent reviewer already approved this task.
func hasQAPass(app core.App, urn string) bool {
	recs, err := app.FindRecordsByFilter("taskReviews", "taskUrn = {:u} && verdict = 'QA_PASS'", "", 1, 0, dbx.Params{"u": urn})
	return err == nil && len(recs) > 0
}

// ReviewAgentTask records an independent verdict and moves the task. The worker
// who produced the proof may never be the reviewer of that proof.
func ReviewAgentTask(app core.App, in ReviewInput) (*core.Record, int, string) {
	if !validVerdicts[in.Verdict] {
		return nil, http.StatusBadRequest, "verdict must be QA_PASS, QA_FAIL or QA_ESCALATE"
	}
	in.Reviewer = strings.TrimSpace(in.Reviewer)
	if in.Reviewer == "" {
		return nil, http.StatusBadRequest, "reviewer is required"
	}
	task, err := app.FindRecordById("tasks", in.TaskID)
	if err != nil {
		return nil, http.StatusNotFound, "task not found"
	}
	urn := task.GetString("urn")
	if urn == "" {
		return nil, http.StatusBadRequest, "task is not part of a plan bundle"
	}
	if task.GetString("status") != "review" {
		return nil, http.StatusConflict, "task is not awaiting review (status " + task.GetString("status") + ")"
	}
	proof := latestProof(app, urn)
	if proof == nil {
		return nil, http.StatusConflict, "no proof recorded for this task"
	}
	if proof.GetString("agentRuntime") == in.Reviewer {
		return nil, http.StatusForbidden, "reviewer must differ from the worker who produced the proof"
	}
	if in.ProofSHA256 != "" && in.ProofSHA256 != proof.GetString("envelopeSha256") {
		return nil, http.StatusConflict, "proof hash does not match the recorded proof"
	}

	col, err := app.FindCollectionByNameOrId("taskReviews")
	if err != nil {
		return nil, http.StatusInternalServerError, err.Error()
	}
	review := core.NewRecord(col)
	review.Set("task", task.Id)
	review.Set("proof", proof.Id)
	review.Set("taskUrn", urn)
	review.Set("taskCode", task.GetString("code"))
	if rel := planRecordID(app, task.GetString("planId")); rel != "" {
		review.Set("plan", rel)
	}
	review.Set("verdict", in.Verdict)
	if in.GateResults != nil {
		raw, _ := json.Marshal(in.GateResults)
		review.Set("gateResults", string(raw))
	}
	review.Set("reviewerRole", "REVIEWER")
	review.Set("reviewerAgent", in.Reviewer)
	review.Set("reviewedAt", time.Now().UTC().Format(time.RFC3339))
	review.Set("proofSha256", proof.GetString("envelopeSha256"))
	if len(in.ResidualRisk) > 0 {
		raw, _ := json.Marshal(in.ResidualRisk)
		review.Set("residualRisk", string(raw))
	}
	if len(in.Advisory) > 0 {
		raw, _ := json.Marshal(in.Advisory)
		review.Set("advisory", string(raw))
	}
	review.Set("withdraws", in.Withdraws)
	review.Set("notes", in.Notes)
	if err := app.Save(review); err != nil {
		return nil, http.StatusInternalServerError, err.Error()
	}

	status := applyVerdict(task, in.Verdict)
	if err := app.Save(task); err != nil {
		return nil, http.StatusInternalServerError, err.Error()
	}
	_, _ = AppendAgentEvent(app, AgentEvent{
		Kind: "review.verdict", Actor: in.Reviewer, Role: "REVIEWER", Status: "ok",
		TaskURN: urn, PlanID: task.GetString("planId"),
		Summary: in.Verdict + " -> task " + status,
	})
	return review, http.StatusOK, ""
}

// applyVerdict moves the task and returns the resulting status. QA_FAIL retries
// the worker until maxQAFails, then escalates instead of looping forever.
func applyVerdict(task *core.Record, verdict string) string {
	attempts := task.GetInt("attempts")
	switch verdict {
	case "QA_PASS":
		task.Set("status", "done")
		task.Set("leasedBy", "")
		task.Set("leaseExpiresAt", "")
		return "done"
	case "QA_FAIL":
		attempts++
		task.Set("attempts", attempts)
		if attempts >= maxQAFails {
			task.Set("status", "blocked")
			return "blocked"
		}
		task.Set("status", "in_progress")
		return "in_progress"
	default:
		task.Set("status", "blocked")
		return "blocked"
	}
}

// AgentReview registers the review route and the state-machine gate. The gate is
// a record hook, not a route check, so no path around it — commit references,
// merge hooks and the legacy complete endpoint all pass through it.
func AgentReview(app core.App) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		g := se.Router.Group("/api/agents")

		g.POST("/review", func(e *core.RequestEvent) error {
			if !HasMinRole(ResolveRequestRole(e, e.Request.URL.Query().Get("project")), "operator") {
				return e.ForbiddenError("Operator role required.", nil)
			}
			var body ReviewInput
			if err := e.BindBody(&body); err != nil {
				return e.BadRequestError("invalid review body", err)
			}
			rec, status, msg := ReviewAgentTask(e.App, body)
			if status != http.StatusOK {
				return e.JSON(status, map[string]any{"error": msg})
			}
			return e.JSON(http.StatusOK, map[string]any{"review": rec})
		})

		g.GET("/reviews", func(e *core.RequestEvent) error {
			if !HasMinRole(ResolveRequestRole(e, e.Request.URL.Query().Get("project")), "viewer") {
				return e.ForbiddenError("Sign in required.", nil)
			}
			recs, err := e.App.FindRecordsByFilter("taskReviews", "", "-created", 100, 0)
			if err != nil {
				return e.InternalServerError("failed to list reviews", err)
			}
			out := make([]map[string]any, 0, len(recs))
			for _, r := range recs {
				out = append(out, map[string]any{
					"id": r.Id, "taskUrn": r.GetString("taskUrn"), "verdict": r.GetString("verdict"),
					"reviewerAgent": r.GetString("reviewerAgent"), "proofSha256": r.GetString("proofSha256"),
					"reviewedAt": r.GetString("reviewedAt"), "notes": r.GetString("notes"),
				})
			}
			return e.JSON(http.StatusOK, map[string]any{"reviews": out})
		})

		return se.Next()
	})

	app.OnRecordUpdate("tasks").BindFunc(func(e *core.RecordEvent) error {
		if e.Record.GetString("status") != "done" {
			return e.Next()
		}
		urn := e.Record.GetString("urn")
		// A task outside a plan bundle is a free-form board item; the QA contract
		// only governs plan-bound work.
		if urn == "" || hasQAPass(e.App, urn) {
			return e.Next()
		}
		e.Record.Set("status", "review")
		return e.Next()
	})
}
