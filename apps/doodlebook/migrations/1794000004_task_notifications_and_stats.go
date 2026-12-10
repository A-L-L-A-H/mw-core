package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

const taskNotificationsCollectionId = "pbc_dlbk_task_notifications"
const projectTaskStatsCollectionId = "pbc_dlbk_project_task_stats"

func init() {
	m.Register(upTaskNotificationsAndStats, downTaskNotificationsAndStats)
}

func upTaskNotificationsAndStats(app core.App) error {
	// 1. taskNotifications collection
	taskNotifications, err := app.FindCollectionByNameOrId("taskNotifications")
	if err != nil {
		taskNotifications = core.NewBaseCollection("taskNotifications", taskNotificationsCollectionId)
	}
	taskNotifications.ListRule = stringPtr("user = @request.auth.id")
	taskNotifications.ViewRule = stringPtr("user = @request.auth.id")
	taskNotifications.CreateRule = nil
	taskNotifications.UpdateRule = stringPtr("user = @request.auth.id && @request.body.user:changed = false && @request.body.task:changed = false && @request.body.processed:changed = false && @request.body.reason:changed = false")
	taskNotifications.DeleteRule = stringPtr("user = @request.auth.id")

	addFieldIfMissing(&taskNotifications.Fields, &core.RelationField{
		Name:         "user",
		CollectionId: "_pb_users_auth_",
		CascadeDelete: true,
		Required:     true,
		MaxSelect:    1,
	})
	addFieldIfMissing(&taskNotifications.Fields, &core.RelationField{
		Name:         "task",
		CollectionId: "pbc_dlbk_tasks",
		CascadeDelete: true,
		Required:     true,
		MaxSelect:    1,
	})
	addFieldIfMissing(&taskNotifications.Fields, &core.RelationField{
		Name:         "taskComment",
		CollectionId: "pbc_dlbk_task_comments",
		CascadeDelete: true,
		Required:     false,
		MaxSelect:    1,
	})
	addFieldIfMissing(&taskNotifications.Fields, &core.SelectField{
		Name:     "reason",
		Values:   []string{"assigned", "mentioned", "commented"},
		Required: true,
		MaxSelect: 1,
	})
	addFieldIfMissing(&taskNotifications.Fields, &core.BoolField{Name: "read", Required: false})
	addFieldIfMissing(&taskNotifications.Fields, &core.BoolField{Name: "processed", Required: false})
	addAutodatesIfMissing(&taskNotifications.Fields)

	taskNotifications.AddIndex("idx_dlbk_task_notif_user", false, "user, read", "")

	if err := app.Save(taskNotifications); err != nil {
		return err
	}

	// 2. projectTaskStats view collection
	projectTaskStats, err := app.FindCollectionByNameOrId("projectTaskStats")
	if err != nil {
		projectTaskStats = core.NewViewCollection("projectTaskStats", projectTaskStatsCollectionId)
	}
	projectTaskStats.ListRule = stringPtr("")
	projectTaskStats.ViewRule = stringPtr("")
	projectTaskStats.CreateRule = nil
	projectTaskStats.UpdateRule = nil
	projectTaskStats.DeleteRule = nil

	// View query: aggregate open tasks and active workflows per project
	// Use project as the id (primary key) for the view
	projectTaskStats.ViewQuery = `
		SELECT
			t.project AS id,
			t.project AS project,
			COUNT(CASE WHEN t.status IN ('backlog', 'todo', 'in_progress', 'review') THEN 1 END) AS totalOpenTasks,
			COUNT(DISTINCT CASE WHEN w.active = true THEN w.id END) AS totalActiveWorkflows
		FROM tasks t
		LEFT JOIN workflows w ON w.project = t.project
		GROUP BY t.project
	`

	addFieldIfMissing(&projectTaskStats.Fields, &core.TextField{
		Name:     "id",
		Required: true,
		Presentable: true,
	})
	addFieldIfMissing(&projectTaskStats.Fields, &core.RelationField{
		Name:         "project",
		CollectionId: "pbc_484305853",
		CascadeDelete: true,
		Required:     true,
		MaxSelect:    1,
	})
	addFieldIfMissing(&projectTaskStats.Fields, &core.NumberField{Name: "totalOpenTasks", Required: false, OnlyInt: true, Min: floatPtr(0)})
	addFieldIfMissing(&projectTaskStats.Fields, &core.NumberField{Name: "totalActiveWorkflows", Required: false, OnlyInt: true, Min: floatPtr(0)})

	if err := app.Save(projectTaskStats); err != nil {
		return err
	}

	return nil
}

func downTaskNotificationsAndStats(app core.App) error {
	if c, err := app.FindCollectionByNameOrId("taskNotifications"); err == nil {
		if err := app.Delete(c); err != nil {
			return err
		}
	}
	if c, err := app.FindCollectionByNameOrId("projectTaskStats"); err == nil {
		if err := app.Delete(c); err != nil {
			return err
		}
	}
	return nil
}