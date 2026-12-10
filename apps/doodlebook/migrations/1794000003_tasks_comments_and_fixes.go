package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

const taskCommentsCollectionId = "pbc_dlbk_task_comments"

func init() {
	m.Register(upTasksCommentsAndFixes, downTasksCommentsAndFixes)
}

func upTasksCommentsAndFixes(app core.App) error {
	// 1. Ensure existing tasks collections have the right repository relation and hardened rules
	if tasks, err := app.FindCollectionByNameOrId("tasks"); err == nil {
		if repoField, ok := tasks.Fields.GetByName("repository").(*core.RelationField); ok {
			repoField.CollectionId = "pbc_1354398535" // repositories collection
		}
		tasks.CreateRule = stringPtr(tasksCreateRule)
		tasks.UpdateRule = stringPtr(tasksUpdateRule)
		tasks.DeleteRule = stringPtr(maintainerRule + ` || author = @request.auth.id`)
		if err := app.Save(tasks); err != nil {
			return err
		}
	}

	// 2. taskComments collection for ticket/task discussions
	comments, err := app.FindCollectionByNameOrId("taskComments")
	if err != nil {
		comments = core.NewBaseCollection("taskComments", taskCommentsCollectionId)
	}
	comments.ListRule = stringPtr("")
	comments.ViewRule = stringPtr("")
	comments.CreateRule = stringPtr(`@request.auth.id != "" && ` + notBannedRule + ` && @request.body.author = @request.auth.id`)
	comments.UpdateRule = stringPtr(`@request.auth.id != "" && ` + notBannedRule + ` && @request.body.task:changed = false && @request.body.author:changed = false && (` + maintainerRule + ` || author = @request.auth.id)`)
	comments.DeleteRule = stringPtr(maintainerRule + ` || author = @request.auth.id`)

	addFieldIfMissing(&comments.Fields, &core.RelationField{
		Name:          "task",
		CollectionId:  tasksCollectionId,
		CascadeDelete: true,
		Required:      true,
		MaxSelect:     1,
	})
	addFieldIfMissing(&comments.Fields, &core.RelationField{
		Name:         "author",
		CollectionId: "_pb_users_auth_",
		Required:     true,
		MaxSelect:    1,
	})
	addFieldIfMissing(&comments.Fields, &core.TextField{
		Name:     "content",
		Required: true,
		Max:      50000,
	})
	addFieldIfMissing(&comments.Fields, &core.FileField{
		Name:      "files",
		MaxSelect: 10,
		MaxSize:   10 * 1024 * 1024,
	})
	addAutodatesIfMissing(&comments.Fields)
	comments.AddIndex("idx_dlbk_task_comments_task", false, "task", "")

	return app.Save(comments)
}

func downTasksCommentsAndFixes(app core.App) error {
	if c, err := app.FindCollectionByNameOrId("taskComments"); err == nil {
		return app.Delete(c)
	}
	return nil
}
