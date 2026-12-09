package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

const (
	reviewsCollectionId       = "pbc_dlbk_reviews"
	reviewCommentsCollectionId = "pbc_dlbk_review_comments"
)

func init() {
	m.Register(upReviews, downReviews)
}

func upReviews(app core.App) error {
	// 1. extend projects with a reviews auto-increment counter
	projects, err := app.FindCollectionByNameOrId("projects")
	if err != nil {
		return err
	}
	if projects.Fields.GetByName("reviewsCounter") == nil {
		projects.Fields.Add(&core.NumberField{
			Name:     "reviewsCounter",
			Help:     "Auto incremented when a new code review is created.",
			Hidden:   true,
			OnlyInt:  true,
			Min:      floatPtr(0),
			Required: false,
		})
		if err := app.Save(projects); err != nil {
			return err
		}
	}

	// 2. reviews collection
	reviews, err := app.FindCollectionByNameOrId("reviews")
	if err != nil {
		reviews = core.NewBaseCollection("reviews", reviewsCollectionId)
	}
	reviews.ListRule = stringPtr(`repository.private = false || ` + maintainerRule)
	reviews.ViewRule = stringPtr(`repository.private = false || ` + maintainerRule)
	reviews.CreateRule = stringPtr(`@request.auth.id != "" && @request.body.author = @request.auth.id`)
	reviews.UpdateRule = stringPtr(maintainerRule + ` || author = @request.auth.id`)
	reviews.DeleteRule = stringPtr(maintainerRule)

	if idField, ok := reviews.Fields.GetByName("id").(*core.TextField); ok {
		idField.Max = 30
		idField.Min = 16
		idField.Pattern = `^[a-z0-9]+\-[0-9]+$`
		idField.AutogeneratePattern = ""
	}

	addFieldIfMissing(&reviews.Fields, &core.RelationField{Name: "project", CollectionId: "pbc_484305853", CascadeDelete: true, Required: true, MaxSelect: 1})
	addFieldIfMissing(&reviews.Fields, &core.RelationField{Name: "repository", CollectionId: "pbc_1354398535", CascadeDelete: true, Required: true, MaxSelect: 1})
	addFieldIfMissing(&reviews.Fields, &core.RelationField{Name: "author", CollectionId: "_pb_users_auth_", CascadeDelete: false, Required: true, MaxSelect: 1})
	addFieldIfMissing(&reviews.Fields, &core.RelationField{Name: "linkedTask", CollectionId: tasksCollectionId, CascadeDelete: false, MaxSelect: 1})
	addFieldIfMissing(&reviews.Fields, &core.TextField{Name: "sourceBranch", Required: true, Max: 200})
	addFieldIfMissing(&reviews.Fields, &core.TextField{Name: "targetBranch", Required: true, Max: 200})
	addFieldIfMissing(&reviews.Fields, &core.TextField{Name: "title", Required: true, Max: 300, Presentable: true})
	addFieldIfMissing(&reviews.Fields, &core.TextField{Name: "description", Max: 100000})
	addFieldIfMissing(&reviews.Fields, &core.SelectField{Name: "status", Values: []string{"open", "merged", "closed"}, MaxSelect: 1, Required: true})
	addFieldIfMissing(&reviews.Fields, &core.TextField{Name: "mergeCommit", Max: 100})
	addFieldIfMissing(&reviews.Fields, &core.RelationField{Name: "mergedBy", CollectionId: "_pb_users_auth_", CascadeDelete: false, MaxSelect: 1})
	addFieldIfMissing(&reviews.Fields, &core.DateField{Name: "mergedAt"})
	addAutodatesIfMissing(&reviews.Fields)

	reviews.AddIndex("idx_dlbk_reviews_project_status", false, "project, status", "")
	if err := app.Save(reviews); err != nil {
		return err
	}

	// 3. reviewComments collection
	reviewComments, err := app.FindCollectionByNameOrId("reviewComments")
	if err != nil {
		reviewComments = core.NewBaseCollection("reviewComments", reviewCommentsCollectionId)
	}
	reviewComments.ListRule = stringPtr(`review.repository.private = false || ` + maintainerRule)
	reviewComments.ViewRule = stringPtr(`review.repository.private = false || ` + maintainerRule)
	reviewComments.CreateRule = stringPtr(`@request.auth.id != "" && @request.body.author = @request.auth.id`)
	reviewComments.UpdateRule = stringPtr(`author = @request.auth.id || ` + maintainerRule)
	reviewComments.DeleteRule = stringPtr(`author = @request.auth.id || ` + maintainerRule)

	addFieldIfMissing(&reviewComments.Fields, &core.RelationField{Name: "review", CollectionId: reviewsCollectionId, CascadeDelete: true, Required: true, MaxSelect: 1})
	addFieldIfMissing(&reviewComments.Fields, &core.RelationField{Name: "author", CollectionId: "_pb_users_auth_", CascadeDelete: false, Required: true, MaxSelect: 1})
	addFieldIfMissing(&reviewComments.Fields, &core.TextField{Name: "filePath", Max: 500})
	addFieldIfMissing(&reviewComments.Fields, &core.NumberField{Name: "line", OnlyInt: true, Min: floatPtr(0)})
	addFieldIfMissing(&reviewComments.Fields, &core.TextField{Name: "content", Required: true, Max: 100000})
	addAutodatesIfMissing(&reviewComments.Fields)

	if err := app.Save(reviewComments); err != nil {
		return err
	}

	// 4. extend workflow triggerType with review events
	workflows, err := app.FindCollectionByNameOrId("workflows")
	if err == nil {
		triggerField, ok := workflows.Fields.GetByName("triggerType").(*core.SelectField)
		if ok {
			hasCreated, hasMerged := false, false
			for _, v := range triggerField.Values {
				if v == "review_created" {
					hasCreated = true
				}
				if v == "review_merged" {
					hasMerged = true
				}
			}
			if !hasCreated || !hasMerged {
				values := append([]string{}, triggerField.Values...)
				if !hasCreated {
					values = append(values, "review_created")
				}
				if !hasMerged {
					values = append(values, "review_merged")
				}
				triggerField.Values = values
				if err := app.Save(workflows); err != nil {
					return err
				}
			}
		}
	}

	return nil
}

func downReviews(app core.App) error {
	if c, err := app.FindCollectionByNameOrId("reviewComments"); err == nil {
		if err := app.Delete(c); err != nil {
			return err
		}
	}
	if c, err := app.FindCollectionByNameOrId("reviews"); err == nil {
		if err := app.Delete(c); err != nil {
			return err
		}
	}
	if projects, err := app.FindCollectionByNameOrId("projects"); err == nil {
		projects.Fields.RemoveByName("reviewsCounter")
		return app.Save(projects)
	}
	return nil
}