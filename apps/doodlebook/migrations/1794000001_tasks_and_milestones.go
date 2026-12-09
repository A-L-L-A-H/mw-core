package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

const (
	milestonesCollectionId = "pbc_dlbk_milestones"
	tasksCollectionId      = "pbc_dlbk_tasks"
)

const maintainerRule = `@request.auth.maintainers_via_user.id ?!= ""`

const notBannedRule = `(
	@request.auth.bans_via_user.id ?= "" ||
	(
		@request.auth.bans_via_user.until ?!= "" &&
		@request.auth.bans_via_user.until ?<= @now
	)
)`

const tasksCreateRule = `@request.auth.id != "" && ` + notBannedRule + ` && @request.body.author = @request.auth.id && (
	` + maintainerRule + ` || (
		@request.body.assignee:isset = false &&
		@request.body.milestone:isset = false &&
		@request.body.labels:isset = false &&
		@request.body.commitRef:isset = false &&
		@request.body.order:isset = false
	)
)`

const tasksUpdateRule = `@request.auth.id != "" && ` + notBannedRule + ` && @request.body.project:changed = false && @request.body.author:changed = false && (
	` + maintainerRule + ` || (
		author = @request.auth.id &&
		@request.body.status:changed = false &&
		@request.body.priority:changed = false &&
		@request.body.assignee:changed = false &&
		@request.body.milestone:changed = false &&
		@request.body.labels:changed = false &&
		@request.body.commitRef:changed = false &&
		@request.body.order:changed = false
	)
)`

func init() {
	m.Register(upTasksAndMilestones, downTasksAndMilestones)
}

func upTasksAndMilestones(app core.App) error {
	// 1. extend projects with a tasks auto-increment counter
	projects, err := app.FindCollectionByNameOrId("projects")
	if err != nil {
		return err
	}
	if projects.Fields.GetByName("tasksCounter") == nil {
		projects.Fields.Add(&core.NumberField{
			Name:     "tasksCounter",
			Help:     "Auto incremented when a new task/ticket is created.",
			Hidden:   true,
			OnlyInt:  true,
			Min:      floatPtr(0),
			Required: false,
		})
		if err := app.Save(projects); err != nil {
			return err
		}
	}

	// 2. milestones collection
	milestones, err := app.FindCollectionByNameOrId("milestones")
	if err != nil {
		milestones = core.NewBaseCollection("milestones", milestonesCollectionId)
	}
	milestones.ListRule = stringPtr("")
	milestones.ViewRule = stringPtr("")
	milestones.CreateRule = stringPtr(maintainerRule)
	milestones.UpdateRule = stringPtr(maintainerRule)
	milestones.DeleteRule = stringPtr(maintainerRule)

	addFieldIfMissing(&milestones.Fields, &core.TextField{Name: "title", Required: true, Max: 200, Presentable: true})
	addFieldIfMissing(&milestones.Fields, &core.TextField{Name: "description", Max: 5000})
	addFieldIfMissing(&milestones.Fields, &core.SelectField{Name: "status", Values: []string{"open", "closed"}, MaxSelect: 1})
	addFieldIfMissing(&milestones.Fields, &core.DateField{Name: "dueDate"})
	addFieldIfMissing(&milestones.Fields, &core.NumberField{Name: "order", OnlyInt: true, Min: floatPtr(0)})
	addFieldIfMissing(&milestones.Fields, &core.RelationField{
		Name:         "project",
		CollectionId: "pbc_484305853",
		CascadeDelete: true,
		Required:     true,
		MaxSelect:    1,
	})
	addAutodatesIfMissing(&milestones.Fields)
	if err := app.Save(milestones); err != nil {
		return err
	}

	// 3. tasks collection (unified tasks and tickets)
	tasks, err := app.FindCollectionByNameOrId("tasks")
	if err != nil {
		tasks = core.NewBaseCollection("tasks", tasksCollectionId)
	}
	tasks.ListRule = stringPtr("")
	tasks.ViewRule = stringPtr("")
	tasks.CreateRule = stringPtr(tasksCreateRule)
	tasks.UpdateRule = stringPtr(tasksUpdateRule)
	tasks.DeleteRule = stringPtr(maintainerRule + ` || author = @request.auth.id`)

	// custom primary key: {projectId}-{number}
	if idField, ok := tasks.Fields.GetByName("id").(*core.TextField); ok {
		idField.Max = 30
		idField.Min = 16
		idField.Pattern = `^[a-z0-9]+\-[0-9]+$`
		idField.AutogeneratePattern = ""
	}

	addFieldIfMissing(&tasks.Fields, &core.RelationField{Name: "project", CollectionId: "pbc_484305853", CascadeDelete: true, Required: true, MaxSelect: 1})
	addFieldIfMissing(&tasks.Fields, &core.RelationField{Name: "milestone", CollectionId: milestonesCollectionId, CascadeDelete: false, MaxSelect: 1})
	addFieldIfMissing(&tasks.Fields, &core.RelationField{Name: "repository", CollectionId: "pbc_1354398535", CascadeDelete: false, MaxSelect: 1})
	addFieldIfMissing(&tasks.Fields, &core.RelationField{Name: "discussion", CollectionId: "pbc_1125843985", CascadeDelete: false, MaxSelect: 1})
	addFieldIfMissing(&tasks.Fields, &core.RelationField{Name: "author", CollectionId: "_pb_users_auth_", CascadeDelete: false, Required: true, MaxSelect: 1})
	addFieldIfMissing(&tasks.Fields, &core.RelationField{Name: "assignee", CollectionId: "_pb_users_auth_", CascadeDelete: false, MaxSelect: 1})
	addFieldIfMissing(&tasks.Fields, &core.RelationField{Name: "labels", CollectionId: "pbc_2193784671", CascadeDelete: false, MaxSelect: 10})
	addFieldIfMissing(&tasks.Fields, &core.SelectField{Name: "type", Values: []string{"task", "ticket", "bug", "feature"}, MaxSelect: 1, Required: true})
	addFieldIfMissing(&tasks.Fields, &core.SelectField{Name: "status", Values: []string{"backlog", "todo", "in_progress", "review", "done", "canceled"}, MaxSelect: 1, Required: true})
	addFieldIfMissing(&tasks.Fields, &core.SelectField{Name: "priority", Values: []string{"low", "medium", "high", "urgent"}, MaxSelect: 1, Required: true})
	addFieldIfMissing(&tasks.Fields, &core.TextField{Name: "title", Required: true, Max: 300, Presentable: true})
	addFieldIfMissing(&tasks.Fields, &core.TextField{Name: "content", Max: 100000})
	addFieldIfMissing(&tasks.Fields, &core.TextField{Name: "commitRef", Max: 100})
	addFieldIfMissing(&tasks.Fields, &core.DateField{Name: "dueDate"})
	addFieldIfMissing(&tasks.Fields, &core.NumberField{Name: "order", OnlyInt: true, Min: floatPtr(0)})
	addFieldIfMissing(&tasks.Fields, &core.FileField{Name: "files", MaxSelect: 10, MaxSize: 10 * 1024 * 1024})
	addAutodatesIfMissing(&tasks.Fields)

	tasks.AddIndex("idx_dlbk_tasks_project_status", false, "project, status", "")
	tasks.AddIndex("idx_dlbk_tasks_project_order", false, "project, status, `order`", "")
	if err := app.Save(tasks); err != nil {
		return err
	}

	return nil
}

func downTasksAndMilestones(app core.App) error {
	if c, err := app.FindCollectionByNameOrId("tasks"); err == nil {
		if err := app.Delete(c); err != nil {
			return err
		}
	}
	if c, err := app.FindCollectionByNameOrId("milestones"); err == nil {
		if err := app.Delete(c); err != nil {
			return err
		}
	}
	if projects, err := app.FindCollectionByNameOrId("projects"); err == nil {
		projects.Fields.RemoveByName("tasksCounter")
		return app.Save(projects)
	}
	return nil
}

func addFieldIfMissing(fields *core.FieldsList, field core.Field) {
	if fields.GetByName(field.GetName()) == nil {
		fields.Add(field)
	}
}

func stringPtr(s string) *string {
	return &s
}

func floatPtr(f float64) *float64 {
	return &f
}

func addAutodatesIfMissing(fields *core.FieldsList) {
	addFieldIfMissing(fields, &core.AutodateField{Name: "created", OnCreate: true, OnUpdate: false})
	addFieldIfMissing(fields, &core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true})
}
