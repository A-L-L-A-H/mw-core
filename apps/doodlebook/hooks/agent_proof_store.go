package hooks

import (
	"encoding/json"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func saveProofRecord(app core.App, proof SchemaProof, task *core.Record, planID string) (*core.Record, error) {
	col, err := app.FindCollectionByNameOrId("taskProofs")
	if err != nil {
		return nil, err
	}
	rec := core.NewRecord(col)
	rec.Set("task", task.Id)
	if rel := planRecordID(app, planID); rel != "" {
		rec.Set("plan", rel)
	}
	rec.Set("code", proof.Code)
	rec.Set("taskUrn", proof.TaskURN)
	rec.Set("planId", planID)
	rec.Set("agentRuntime", proof.AgentRuntime)
	rec.Set("modelTier", proof.ModelTier)
	rec.Set("commands", mustJSON(proof.Commands))
	rec.Set("diffFiles", mustJSON(proof.DiffFiles))
	rec.Set("ownerFilesVerified", proof.OwnerFilesVerified)
	rec.Set("criteriaState", mustJSON(proof.AcceptanceCriteriaState))
	if proof.CommitSHA != nil {
		rec.Set("commitSha", *proof.CommitSHA)
	}
	rec.Set("parentProofHashes", mustJSON(proof.ParentProofHashes))
	rec.Set("verifiedAt", proof.VerifiedAt)
	rec.Set("envelopeSha256", proof.EnvelopeSHA256)
	if err := app.Save(rec); err != nil {
		return nil, err
	}
	return rec, nil
}

func mustJSON(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return "null"
	}
	return string(raw)
}

// planRecordID resolves a planId string to its `plans` record id. Plans are
// imported separately from the bundle, so a plan that has not been imported yet
// simply has no relation row — the planId column stays the authoritative
// reference and the relation is best-effort.
func planRecordID(app core.App, planID string) string {
	if planID == "" {
		return ""
	}
	recs, err := app.FindRecordsByFilter("plans", "planId = {:p}", "", 1, 0, dbx.Params{"p": planID})
	if err != nil || len(recs) == 0 {
		return ""
	}
	return recs[0].Id
}

// SubmitAgentProof records evidence and moves the task to `review`. It never
// completes a task: only an independent QA_PASS does that, and the record hook in
// agent_review.go enforces that on every write path.
func SubmitAgentProof(app core.App, in ProofInput) (*core.Record, SchemaProof, int, string) {
	task, err := app.FindRecordById("tasks", in.TaskID)
	if err != nil {
		return nil, SchemaProof{}, http.StatusNotFound, "task not found"
	}
	if owner := task.GetString("leasedBy"); owner != "" && owner != in.Agent {
		return nil, SchemaProof{}, http.StatusConflict, "task leased by " + owner
	}
	proof, err := proofFromInput(in, task, in.Agent)
	if err != nil {
		return nil, SchemaProof{}, http.StatusBadRequest, err.Error()
	}
	if off := ScopeViolation(task.GetString("governance"), proof.DiffFiles); off != "" {
		return nil, SchemaProof{}, http.StatusForbidden, "diff outside owner_files: " + off
	}

	existing, err := app.FindRecordsByFilter("taskProofs", "taskUrn = {:u}", "created", 1, 0, dbx.Params{"u": proof.TaskURN})
	if err == nil && len(existing) > 0 {
		if existing[0].GetString("envelopeSha256") != proof.EnvelopeSHA256 {
			return nil, SchemaProof{}, http.StatusConflict, ErrProofEnvelopeConflict.Error()
		}
		return existing[0], proof, http.StatusOK, ""
	}

	rec, err := saveProofRecord(app, proof, task, task.GetString("planId"))
	if err != nil {
		return nil, SchemaProof{}, http.StatusInternalServerError, err.Error()
	}
	task.Set("status", "review")
	task.Set("proofHash", proof.EnvelopeSHA256)
	if proof.CommitSHA != nil {
		task.Set("commitRef", *proof.CommitSHA)
	}
	if err := app.Save(task); err != nil {
		return nil, SchemaProof{}, http.StatusInternalServerError, err.Error()
	}
	_, _ = AppendAgentEvent(app, AgentEvent{
		Kind: "task.submitted", Actor: in.Agent, Role: "WORKER", Status: "ok",
		TaskURN: proof.TaskURN, PlanID: task.GetString("planId"),
		Summary: "proof submitted; awaiting review",
	})
	return rec, proof, http.StatusOK, ""
}

// AgentProofs registers the evidence routes. Reading a proof returns the exact
// contract document, so the offline gate can validate a live record unchanged.
func AgentProofs(app core.App) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		g := se.Router.Group("/api/agents")

		g.POST("/submit-proof", func(e *core.RequestEvent) error {
			if !HasMinRole(ResolveRequestRole(e, e.Request.URL.Query().Get("project")), "operator") {
				return e.ForbiddenError("Operator role required.", nil)
			}
			var body ProofInput
			if err := e.BindBody(&body); err != nil {
				return e.BadRequestError("invalid proof body", err)
			}
			rec, proof, status, msg := SubmitAgentProof(e.App, body)
			if status != http.StatusOK {
				return e.JSON(status, map[string]any{"error": msg})
			}
			return e.JSON(http.StatusOK, map[string]any{"proof": rec, "evidence": proof})
		})

		g.GET("/proofs", func(e *core.RequestEvent) error {
			if !HasMinRole(ResolveRequestRole(e, e.Request.URL.Query().Get("project")), "viewer") {
				return e.ForbiddenError("Sign in required.", nil)
			}
			recs, err := e.App.FindRecordsByFilter("taskProofs", "", "-created", 100, 0)
			if err != nil {
				return e.InternalServerError("failed to list proofs", err)
			}
			out := make([]map[string]any, 0, len(recs))
			for _, r := range recs {
				out = append(out, map[string]any{
					"id": r.Id, "taskUrn": r.GetString("taskUrn"), "code": r.GetString("code"),
					"agentRuntime": r.GetString("agentRuntime"), "verifiedAt": r.GetString("verifiedAt"),
					"envelopeSha256": r.GetString("envelopeSha256"),
				})
			}
			return e.JSON(http.StatusOK, map[string]any{"proofs": out})
		})

		g.GET("/proofs/export/{id}", func(e *core.RequestEvent) error {
			if !HasMinRole(ResolveRequestRole(e, e.Request.URL.Query().Get("project")), "viewer") {
				return e.ForbiddenError("Sign in required.", nil)
			}
			rec, err := e.App.FindRecordById("taskProofs", e.Request.PathValue("id"))
			if err != nil {
				return e.NotFoundError("proof not found", err)
			}
			return e.JSON(http.StatusOK, SchemaProofFromRecord(rec))
		})

		return se.Next()
	})
}

// SchemaProofFromRecord rebuilds the contract document from stored columns. The
// field order is fixed by the struct, so re-hashing reproduces the stored
// envelope and any post-hoc edit is detectable.
func SchemaProofFromRecord(rec *core.Record) SchemaProof {
	proof := SchemaProof{
		SchemaVersion:           "1.0.0",
		TaskURN:                 rec.GetString("taskUrn"),
		Code:                    rec.GetString("code"),
		AgentRuntime:            rec.GetString("agentRuntime"),
		ModelTier:               rec.GetString("modelTier"),
		VerifiedAt:              rec.GetString("verifiedAt"),
		EnvelopeSHA256:          rec.GetString("envelopeSha256"),
		OwnerFilesVerified:      rec.GetBool("ownerFilesVerified"),
		Commands:                []StoredCommand{},
		DiffFiles:               []string{},
		AcceptanceCriteriaState: []StoredCriterion{},
	}
	_ = json.Unmarshal([]byte(rec.GetString("commands")), &proof.Commands)
	_ = json.Unmarshal([]byte(rec.GetString("diffFiles")), &proof.DiffFiles)
	_ = json.Unmarshal([]byte(rec.GetString("criteriaState")), &proof.AcceptanceCriteriaState)
	_ = json.Unmarshal([]byte(rec.GetString("parentProofHashes")), &proof.ParentProofHashes)
	if sha := strings.TrimSpace(rec.GetString("commitSha")); sha != "" {
		proof.CommitSHA = &sha
	}
	return proof
}
