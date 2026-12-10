package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

const workflowSecretsCollectionId = "pbc_dlbk_workflow_secrets"

func init() {
	m.Register(upWorkflowSecrets, downWorkflowSecrets)
}

func upWorkflowSecrets(app core.App) error {
	workflowSecrets, err := app.FindCollectionByNameOrId("workflowSecrets")
	if err != nil {
		workflowSecrets = core.NewBaseCollection("workflowSecrets", workflowSecretsCollectionId)
	}
	workflowSecrets.ListRule = stringPtr(maintainerRule)
	workflowSecrets.ViewRule = stringPtr(maintainerRule)
	workflowSecrets.CreateRule = stringPtr(maintainerRule)
	workflowSecrets.UpdateRule = stringPtr(maintainerRule)
	workflowSecrets.DeleteRule = stringPtr(maintainerRule)

	addFieldIfMissing(&workflowSecrets.Fields, &core.RelationField{
		Name:          "project",
		CollectionId:  "pbc_484305853",
		CascadeDelete: true,
		Required:      true,
		MaxSelect:     1,
	})
	addFieldIfMissing(&workflowSecrets.Fields, &core.TextField{Name: "key", Required: true, Max: 100, Pattern: `^[A-Z0-9_]+$`})
	addFieldIfMissing(&workflowSecrets.Fields, &core.TextField{Name: "value", Required: true, Max: 10000})
	addFieldIfMissing(&workflowSecrets.Fields, &core.TextField{Name: "description", Max: 500})
	addAutodatesIfMissing(&workflowSecrets.Fields)

	workflowSecrets.AddIndex("idx_dlbk_wf_secrets_proj_key", true, "project, `key`", "")

	return app.Save(workflowSecrets)
}

func downWorkflowSecrets(app core.App) error {
	if c, err := app.FindCollectionByNameOrId("workflowSecrets"); err == nil {
		return app.Delete(c)
	}
	return nil
}