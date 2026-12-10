package migrations

import (
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

// Plan bundle projection columns (TaskOS split-authority, see ADR-001).
//
// `wave`, `dependsOn`, `ownerGlobs`, `leasedBy`, `leaseExpiresAt`, `proofHash`
// and `verifySummary` already exist from 1794000009_agent_leases.go. What is
// missing for an idempotent `.plan` -> `tasks` projection is the task identity
// (`urn`), its plan (`planId`), the files the task may touch (`ownerFiles`) and
// the evidence artifact it must produce (`evidenceRef`).
const planSyncURNIndex = "idx_dlbk_tasks_urn"

func init() {
	m.Register(upPlanSyncTasks, downPlanSyncTasks)
}

func upPlanSyncTasks(app core.App) error {
	tasks, err := app.FindCollectionByNameOrId("tasks")
	if err != nil {
		return err
	}

	// 128 and not 64: real bundle URNs are 75 characters
	// ("urn:mw:work:<org>/<repo>:<plan>:<wave>/<code>"), and a 64 max would
	// reject every genuine import with a max-length validation error.
	addFieldIfMissing(&tasks.Fields, &core.TextField{Name: "urn", Max: 128})
	addFieldIfMissing(&tasks.Fields, &core.TextField{Name: "planId", Max: 64})
	addFieldIfMissing(&tasks.Fields, &core.JSONField{Name: "ownerFiles", MaxSize: 50000})
	addFieldIfMissing(&tasks.Fields, &core.TextField{Name: "evidenceRef", Max: 500})

	if !taskIndexExists(tasks, planSyncURNIndex) {
		// Partial on purpose: PocketBase stores unset TextFields as "", so a plain
		// unique index would let only one non-projected task exist in the whole
		// collection. Uniqueness is only meaningful for real URNs.
		tasks.AddIndex(planSyncURNIndex, true, "urn", "urn != ''")
	}

	return app.Save(tasks)
}

func downPlanSyncTasks(app core.App) error {
	tasks, err := app.FindCollectionByNameOrId("tasks")
	if err != nil {
		return nil
	}
	for _, field := range []string{"urn", "planId", "ownerFiles", "evidenceRef"} {
		tasks.Fields.RemoveByName(field)
	}
	tasks.RemoveIndex(planSyncURNIndex)
	return app.Save(tasks)
}

func taskIndexExists(collection *core.Collection, name string) bool {
	for _, index := range collection.Indexes {
		if strings.Contains(index, "`"+name+"`") || strings.Contains(index, name+" ") {
			return true
		}
	}
	return false
}
