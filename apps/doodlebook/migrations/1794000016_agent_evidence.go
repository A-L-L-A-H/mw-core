package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

// Evidence and telemetry for the control plane. All three collections are
// append-only: UpdateRule and DeleteRule are nil, so a record can be written but
// never edited or removed. That is what makes a proof or a verdict evidence.
const (
	taskProofsCollectionID  = "pbc_dlbk_task_proofs"
	taskReviewsCollectionID = "pbc_dlbk_task_reviews"
	agentEventsCollectionID = "pbc_dlbk_agent_events"
)

var agentEventKinds = []string{
	"task.claimed", "task.heartbeat", "task.submitted", "task.released", "task.blocked",
	"review.verdict", "gate.run", "hook.exec", "mcp.call", "usage.token",
	"plan.import", "plan.export", "plan.evidence", "error",
}

var agentEventStatuses = []string{"running", "ok", "warn", "fail"}
var agentEventRoles = []string{"ROCKSOUL", "LEADER", "WORKER", "REVIEWER", "PLATFORM", "system"}
var modelTiers = []string{"fast", "standard", "deep", "human"}
var qaVerdicts = []string{"QA_PASS", "QA_FAIL", "QA_ESCALATE"}

func init() {
	m.Register(upAgentEvidence, downAgentEvidence)
}

func upAgentEvidence(app core.App) error {
	for _, step := range []func(core.App) error{upTaskProofs, upTaskReviews, upAgentEvents} {
		if err := step(app); err != nil {
			return err
		}
	}
	return nil
}

func downAgentEvidence(app core.App) error {
	for _, name := range []string{"agentEvents", "taskReviews", "taskProofs"} {
		if c, err := app.FindCollectionByNameOrId(name); err == nil {
			if err := app.Delete(c); err != nil {
				return err
			}
		}
	}
	return nil
}

func upTaskProofs(app core.App) error {
	col, err := app.FindCollectionByNameOrId("taskProofs")
	if err != nil {
		col = core.NewBaseCollection("taskProofs", taskProofsCollectionID)
	}
	// Read-only to everyone: a proof is written by the worker's completion and
	// read by the reviewer and the dashboard.
	col.ListRule = stringPtr(maintainerRule)
	col.ViewRule = stringPtr(maintainerRule)
	col.CreateRule = nil
	col.UpdateRule = nil
	col.DeleteRule = nil

	addFieldIfMissing(&col.Fields, &core.RelationField{Name: "task", CollectionId: tasksCollectionId, CascadeDelete: false, MaxSelect: 1})
	addFieldIfMissing(&col.Fields, &core.RelationField{Name: "plan", CollectionId: plansCollectionID, CascadeDelete: false, MaxSelect: 1})
	addFieldIfMissing(&col.Fields, &core.TextField{Name: "code", Max: 64})
	addFieldIfMissing(&col.Fields, &core.TextField{Name: "taskUrn", Required: true, Max: 128})
	addFieldIfMissing(&col.Fields, &core.TextField{Name: "planId", Max: 64})
	addFieldIfMissing(&col.Fields, &core.TextField{Name: "agentRuntime", Required: true, Max: 120})
	addFieldIfMissing(&col.Fields, &core.SelectField{Name: "modelTier", Values: modelTiers, MaxSelect: 1})
	addFieldIfMissing(&col.Fields, &core.JSONField{Name: "commands", MaxSize: 50000})
	addFieldIfMissing(&col.Fields, &core.JSONField{Name: "diffFiles", MaxSize: 50000})
	addFieldIfMissing(&col.Fields, &core.BoolField{Name: "ownerFilesVerified"})
	addFieldIfMissing(&col.Fields, &core.JSONField{Name: "criteriaState", MaxSize: 50000})
	addFieldIfMissing(&col.Fields, &core.TextField{Name: "commitSha", Max: 64})
	addFieldIfMissing(&col.Fields, &core.JSONField{Name: "parentProofHashes", MaxSize: 20000})
	addFieldIfMissing(&col.Fields, &core.TextField{Name: "verifiedAt", Required: true, Max: 40})
	addFieldIfMissing(&col.Fields, &core.TextField{Name: "envelopeSha256", Max: 64})
	addFieldIfMissing(&col.Fields, &core.TextField{Name: "proofHash", Max: 64})
	addAutodatesIfMissing(&col.Fields)

	if !taskIndexExists(col, "idx_dlbk_task_proofs_urn") {
		col.AddIndex("idx_dlbk_task_proofs_urn", false, "taskUrn, envelopeSha256", "")
	}
	return app.Save(col)
}

func upTaskReviews(app core.App) error {
	col, err := app.FindCollectionByNameOrId("taskReviews")
	if err != nil {
		col = core.NewBaseCollection("taskReviews", taskReviewsCollectionID)
	}
	col.ListRule = stringPtr(maintainerRule)
	col.ViewRule = stringPtr(maintainerRule)
	col.CreateRule = nil
	col.UpdateRule = nil
	col.DeleteRule = nil

	addFieldIfMissing(&col.Fields, &core.RelationField{Name: "task", CollectionId: tasksCollectionId, CascadeDelete: false, MaxSelect: 1})
	addFieldIfMissing(&col.Fields, &core.RelationField{Name: "proof", CollectionId: taskProofsCollectionID, CascadeDelete: false, MaxSelect: 1})
	addFieldIfMissing(&col.Fields, &core.RelationField{Name: "plan", CollectionId: plansCollectionID, CascadeDelete: false, MaxSelect: 1})
	addFieldIfMissing(&col.Fields, &core.TextField{Name: "taskUrn", Required: true, Max: 128})
	addFieldIfMissing(&col.Fields, &core.TextField{Name: "taskCode", Max: 64})
	addFieldIfMissing(&col.Fields, &core.SelectField{Name: "verdict", Required: true, Values: qaVerdicts, MaxSelect: 1})
	addFieldIfMissing(&col.Fields, &core.JSONField{Name: "gateResults", MaxSize: 50000})
	addFieldIfMissing(&col.Fields, &core.TextField{Name: "reviewerRole", Required: true, Max: 40})
	addFieldIfMissing(&col.Fields, &core.TextField{Name: "reviewerAgent", Required: true, Max: 120})
	addFieldIfMissing(&col.Fields, &core.TextField{Name: "reviewedAt", Required: true, Max: 40})
	addFieldIfMissing(&col.Fields, &core.TextField{Name: "proofSha256", Max: 64})
	addFieldIfMissing(&col.Fields, &core.JSONField{Name: "residualRisk", MaxSize: 20000})
	addFieldIfMissing(&col.Fields, &core.JSONField{Name: "advisory", MaxSize: 20000})
	addFieldIfMissing(&col.Fields, &core.TextField{Name: "withdraws", Max: 128})
	addFieldIfMissing(&col.Fields, &core.TextField{Name: "notes", Max: 4000})
	addAutodatesIfMissing(&col.Fields)

	if !taskIndexExists(col, "idx_dlbk_task_reviews_urn") {
		col.AddIndex("idx_dlbk_task_reviews_urn", false, "taskUrn, verdict", "")
	}
	return app.Save(col)
}

func upAgentEvents(app core.App) error {
	col, err := app.FindCollectionByNameOrId("agentEvents")
	if err != nil {
		col = core.NewBaseCollection("agentEvents", agentEventsCollectionID)
	}
	// Write-once telemetry. The dashboard subscribes to it for the live feed.
	col.ListRule = stringPtr(maintainerRule)
	col.ViewRule = stringPtr(maintainerRule)
	col.CreateRule = nil
	col.UpdateRule = nil
	col.DeleteRule = nil

	addFieldIfMissing(&col.Fields, &core.TextField{Name: "ts", Required: true, Max: 40})
	addFieldIfMissing(&col.Fields, &core.SelectField{Name: "kind", Required: true, Values: agentEventKinds, MaxSelect: 1})
	addFieldIfMissing(&col.Fields, &core.TextField{Name: "actor", Required: true, Max: 120})
	addFieldIfMissing(&col.Fields, &core.SelectField{Name: "role", Values: agentEventRoles, MaxSelect: 1})
	addFieldIfMissing(&col.Fields, &core.TextField{Name: "repo", Max: 100})
	addFieldIfMissing(&col.Fields, &core.TextField{Name: "planId", Max: 64})
	addFieldIfMissing(&col.Fields, &core.TextField{Name: "taskUrn", Max: 128})
	addFieldIfMissing(&col.Fields, &core.SelectField{Name: "status", Required: true, Values: agentEventStatuses, MaxSelect: 1})
	addFieldIfMissing(&col.Fields, &core.TextField{Name: "summary", Required: true, Max: 500})
	addFieldIfMissing(&col.Fields, &core.JSONField{Name: "payload", MaxSize: 50000})
	addFieldIfMissing(&col.Fields, &core.NumberField{Name: "durationMs", OnlyInt: true, Min: floatPtr(0)})
	addAutodatesIfMissing(&col.Fields)

	if !taskIndexExists(col, "idx_dlbk_agent_events_ts") {
		col.AddIndex("idx_dlbk_agent_events_ts", false, "ts", "")
	}
	return app.Save(col)
}
