package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

// Control plane v2 (ADR-006). `.plan/` is retired: the plan registry, the
// manifest and the work-order fields move into PocketBase so a plan can be read
// by the board without a filesystem. This migration adds the `plans` collection
// and closes the nine bundle fields ADR-005 recorded as unstorable.
const (
	plansCollectionID = "pbc_dlbk_plans"
	projectsColID     = "pbc_484305853"
)

// planBuckets mirrors contracts/ecosystem/v1/registry.schema.json. One enum so a
// plan can never sit in two buckets at once.
var planBuckets = []string{
	"active", "completed", "absorbed", "superseded", "retired", "dormant", "frozen_unresolved",
}

func init() {
	m.Register(upControlPlaneV2, downControlPlaneV2)
}

func upControlPlaneV2(app core.App) error {
	if err := upPlans(app); err != nil {
		return err
	}
	return upTaskPlanFields(app)
}

func downControlPlaneV2(app core.App) error {
	if err := downTaskPlanFields(app); err != nil {
		return err
	}
	if c, err := app.FindCollectionByNameOrId("plans"); err == nil {
		return app.Delete(c)
	}
	return nil
}

func upPlans(app core.App) error {
	plans, err := app.FindCollectionByNameOrId("plans")
	if err != nil {
		plans = core.NewBaseCollection("plans", plansCollectionID)
	}
	plans.ListRule = stringPtr(maintainerRule)
	plans.ViewRule = stringPtr(maintainerRule)
	plans.CreateRule = stringPtr(maintainerRule)
	// A plan is content, not execution state: content is edited by the owner,
	// never by a worker through the board.
	plans.UpdateRule = stringPtr(maintainerRule)
	plans.DeleteRule = stringPtr(maintainerRule)

	addFieldIfMissing(&plans.Fields, &core.TextField{Name: "planId", Required: true, Max: 64, Presentable: true})
	addFieldIfMissing(&plans.Fields, &core.TextField{Name: "title", Required: true, Max: 200, Presentable: true})
	addFieldIfMissing(&plans.Fields, &core.RelationField{Name: "project", CollectionId: projectsColID, CascadeDelete: false, MaxSelect: 1})
	addFieldIfMissing(&plans.Fields, &core.SelectField{Name: "bucket", Required: true, Values: planBuckets, MaxSelect: 1})
	addFieldIfMissing(&plans.Fields, &core.TextField{Name: "repoOrg", Max: 100})
	addFieldIfMissing(&plans.Fields, &core.TextField{Name: "repoName", Max: 100})
	addFieldIfMissing(&plans.Fields, &core.TextField{Name: "targetBranch", Max: 100})
	addFieldIfMissing(&plans.Fields, &core.JSONField{Name: "executionPolicy", MaxSize: 20000})
	addFieldIfMissing(&plans.Fields, &core.JSONField{Name: "wavesMeta", MaxSize: 50000})
	addFieldIfMissing(&plans.Fields, &core.TextField{Name: "adrContent", Max: 200000})
	addFieldIfMissing(&plans.Fields, &core.TextField{Name: "schemaVersion", Max: 16})
	addAutodatesIfMissing(&plans.Fields)

	if !taskIndexExists(plans, "idx_dlbk_plans_planid") {
		plans.AddIndex("idx_dlbk_plans_planid", true, "planId", "")
	}
	return app.Save(plans)
}

// upTaskPlanFields closes the fields ADR-005 listed as lost: code, risk tier,
// model tier, delivery stage, attempts and the governance/verification/knowledge
// blocks the claiming agent needs before it starts.
func upTaskPlanFields(app core.App) error {
	tasks, err := app.FindCollectionByNameOrId("tasks")
	if err != nil {
		return err
	}
	addFieldIfMissing(&tasks.Fields, &core.TextField{Name: "code", Max: 64})
	addFieldIfMissing(&tasks.Fields, &core.RelationField{Name: "plan", CollectionId: plansCollectionID, CascadeDelete: false, MaxSelect: 1})
	addFieldIfMissing(&tasks.Fields, &core.SelectField{Name: "riskTier", Values: []string{"R1", "R2", "R3", "R4"}, MaxSelect: 1})
	addFieldIfMissing(&tasks.Fields, &core.SelectField{Name: "modelTier", Values: []string{"fast", "standard", "deep", "human"}, MaxSelect: 1})
	addFieldIfMissing(&tasks.Fields, &core.TextField{Name: "deliveryStage", Max: 64})
	addFieldIfMissing(&tasks.Fields, &core.NumberField{Name: "attempts", OnlyInt: true, Min: floatPtr(0)})
	addFieldIfMissing(&tasks.Fields, &core.NumberField{Name: "tokenBudget", OnlyInt: true, Min: floatPtr(0)})
	addFieldIfMissing(&tasks.Fields, &core.JSONField{Name: "governance", MaxSize: 50000})
	addFieldIfMissing(&tasks.Fields, &core.JSONField{Name: "verification", MaxSize: 50000})
	addFieldIfMissing(&tasks.Fields, &core.JSONField{Name: "knowledge", MaxSize: 50000})
	return app.Save(tasks)
}

func downTaskPlanFields(app core.App) error {
	tasks, err := app.FindCollectionByNameOrId("tasks")
	if err != nil {
		return nil
	}
	for _, f := range []string{"code", "plan", "riskTier", "modelTier", "deliveryStage", "attempts", "tokenBudget", "governance", "verification", "knowledge"} {
		tasks.Fields.RemoveByName(f)
	}
	return app.Save(tasks)
}
