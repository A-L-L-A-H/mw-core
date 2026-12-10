package hooks

import (
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// planBuckets mirrors the `plans.bucket` select values from migration 1794000015.
// A bucket is derived from the projected work: a plan with an open task is
// active, a plan whose tasks all finished is completed.
func planBucketFor(app core.App, planID string) string {
	open, err := app.FindRecordsByFilter("tasks",
		"planId = {:p} && status != 'done' && status != 'canceled'", "", 1, 0, dbx.Params{"p": planID})
	if err != nil || len(open) > 0 {
		return "active"
	}
	return "completed"
}

// ensurePlanRecord upserts the `plans` header for a planId. ImportPlanBundle
// projects tasks only, so the header is materialised here instead of inside the
// 768-line syncer, which is frozen by the code-minimalism ratchet.
func ensurePlanRecord(app core.App, planID, projectID string) error {
	planID = strings.TrimSpace(planID)
	if planID == "" {
		return nil
	}
	col, err := app.FindCollectionByNameOrId("plans")
	if err != nil {
		return err
	}

	rec, err := app.FindFirstRecordByData("plans", "planId", planID)
	if err != nil {
		rec = core.NewRecord(col)
		rec.Set("planId", planID)
		rec.Set("title", planID)
	}
	if projectID != "" {
		rec.Set("project", projectID)
	}
	rec.Set("bucket", planBucketFor(app, planID))
	rec.Set("schemaVersion", "1.0.0")
	return app.Save(rec)
}

// backfillPlans materialises a header for every planId the task table already
// carries, so a workspace imported before this hook existed still lists plans.
func backfillPlans(app core.App) error {
	col, err := app.FindCollectionByNameOrId("plans")
	if err != nil {
		return err
	}
	existing, err := app.FindAllRecords(col)
	if err != nil {
		return err
	}
	seen := make(map[string]bool, len(existing))
	for _, rec := range existing {
		seen[rec.GetString("planId")] = true
	}

	tasks, err := app.FindAllRecords("tasks")
	if err != nil {
		return err
	}
	for _, task := range tasks {
		planID := strings.TrimSpace(task.GetString("planId"))
		if planID == "" || seen[planID] {
			continue
		}
		seen[planID] = true
		if err := ensurePlanRecord(app, planID, task.GetString("project")); err != nil {
			return err
		}
	}
	return nil
}

// PlanRecords keeps the `plans` collection in step with the planIds that tasks
// carry: once at boot for whatever is already stored, then on every new task.
func PlanRecords(app core.App) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		if err := backfillPlans(app); err != nil {
			app.Logger().Warn("plan header backfill skipped", "error", err)
		}
		return se.Next()
	})

	app.OnRecordAfterCreateSuccess("tasks").BindFunc(func(e *core.RecordEvent) error {
		if err := ensurePlanRecord(e.App, e.Record.GetString("planId"), e.Record.GetString("project")); err != nil {
			e.App.Logger().Warn("plan header upsert skipped", "planId", e.Record.GetString("planId"), "error", err)
		}
		return e.Next()
	})
}
