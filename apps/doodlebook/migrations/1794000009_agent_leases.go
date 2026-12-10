package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(upAgentLeasesOnTasks, downAgentLeasesOnTasks)
}

func upAgentLeasesOnTasks(app core.App) error {
	tasks, err := app.FindCollectionByNameOrId("tasks")
	if err != nil {
		return err
	}

	addFieldIfMissing(&tasks.Fields, &core.TextField{Name: "wave", Max: 64})
	addFieldIfMissing(&tasks.Fields, &core.JSONField{Name: "dependsOn", MaxSize: 50000})
	addFieldIfMissing(&tasks.Fields, &core.JSONField{Name: "ownerGlobs", MaxSize: 50000})
	addFieldIfMissing(&tasks.Fields, &core.TextField{Name: "leasedBy", Max: 120})
	addFieldIfMissing(&tasks.Fields, &core.TextField{Name: "leaseExpiresAt", Max: 64})
	addFieldIfMissing(&tasks.Fields, &core.TextField{Name: "proofHash", Max: 128})
	addFieldIfMissing(&tasks.Fields, &core.TextField{Name: "verifySummary", Max: 4000})

	return app.Save(tasks)
}

func downAgentLeasesOnTasks(app core.App) error {
	tasks, err := app.FindCollectionByNameOrId("tasks")
	if err != nil {
		return nil
	}
	for _, f := range []string{"wave", "dependsOn", "ownerGlobs", "leasedBy", "leaseExpiresAt", "proofHash", "verifySummary"} {
		tasks.Fields.RemoveByName(f)
	}
	return app.Save(tasks)
}
