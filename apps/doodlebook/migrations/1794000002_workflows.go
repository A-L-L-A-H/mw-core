package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

const (
	workflowsCollectionId        = "pbc_dlbk_workflows"
	workflowExecutionsCollection = "pbc_dlbk_workflow_executions"
)

func init() {
	m.Register(upWorkflows, downWorkflows)
}

func upWorkflows(app core.App) error {
	// workflows
	workflows, err := app.FindCollectionByNameOrId("workflows")
	if err != nil {
		workflows = core.NewBaseCollection("workflows", workflowsCollectionId)
	}
	workflows.ListRule = stringPtr("")
	workflows.ViewRule = stringPtr("")
	workflows.CreateRule = stringPtr(maintainerRule)
	workflows.UpdateRule = stringPtr(maintainerRule)
	workflows.DeleteRule = stringPtr(maintainerRule)

	addFieldIfMissing(&workflows.Fields, &core.RelationField{Name: "project", CollectionId: "pbc_484305853", CascadeDelete: true, Required: true, MaxSelect: 1})
	addFieldIfMissing(&workflows.Fields, &core.TextField{Name: "name", Required: true, Max: 200, Presentable: true})
	addFieldIfMissing(&workflows.Fields, &core.TextField{Name: "description", Max: 5000})
	addFieldIfMissing(&workflows.Fields, &core.BoolField{Name: "active"})
	addFieldIfMissing(&workflows.Fields, &core.SelectField{
		Name:      "triggerType",
		Values:    []string{"manual", "webhook", "cron", "git_push", "task_created", "task_status_changed", "discussion_created"},
		MaxSelect: 1,
	})
	addFieldIfMissing(&workflows.Fields, &core.TextField{Name: "cronExpr", Max: 100})
	addFieldIfMissing(&workflows.Fields, &core.TextField{Name: "webhookSecret", Max: 200})
	addFieldIfMissing(&workflows.Fields, &core.JSONField{Name: "nodes", MaxSize: 2 * 1024 * 1024})
	addFieldIfMissing(&workflows.Fields, &core.JSONField{Name: "edges", MaxSize: 2 * 1024 * 1024})
	addFieldIfMissing(&workflows.Fields, &core.DateField{Name: "lastRunAt"})
	addFieldIfMissing(&workflows.Fields, &core.SelectField{Name: "lastRunStatus", Values: []string{"success", "failed", "running"}, MaxSelect: 1})
	addAutodatesIfMissing(&workflows.Fields)
	workflows.AddIndex("idx_dlbk_workflows_project", false, "project", "")
	if err := app.Save(workflows); err != nil {
		return err
	}

	// workflow executions
	executions, err := app.FindCollectionByNameOrId("workflowExecutions")
	if err != nil {
		executions = core.NewBaseCollection("workflowExecutions", workflowExecutionsCollection)
	}
	executions.ListRule = stringPtr(maintainerRule)
	executions.ViewRule = stringPtr(maintainerRule)
	executions.CreateRule = nil
	executions.UpdateRule = nil
	executions.DeleteRule = stringPtr(maintainerRule)

	addFieldIfMissing(&executions.Fields, &core.RelationField{Name: "workflow", CollectionId: workflowsCollectionId, CascadeDelete: true, Required: true, MaxSelect: 1})
	addFieldIfMissing(&executions.Fields, &core.TextField{Name: "triggerEvent", Max: 200})
	addFieldIfMissing(&executions.Fields, &core.SelectField{Name: "status", Values: []string{"running", "success", "failed"}, MaxSelect: 1, Required: true})
	addFieldIfMissing(&executions.Fields, &core.JSONField{Name: "inputPayload", MaxSize: 2 * 1024 * 1024})
	addFieldIfMissing(&executions.Fields, &core.JSONField{Name: "nodeLogs", MaxSize: 5 * 1024 * 1024})
	addFieldIfMissing(&executions.Fields, &core.JSONField{Name: "outputPayload", MaxSize: 2 * 1024 * 1024})
	addFieldIfMissing(&executions.Fields, &core.NumberField{Name: "durationMs", OnlyInt: true, Min: floatPtr(0)})
	addAutodatesIfMissing(&executions.Fields)
	executions.AddIndex("idx_dlbk_exec_workflow", false, "workflow", "")
	if err := app.Save(executions); err != nil {
		return err
	}

	return nil
}

func downWorkflows(app core.App) error {
	if c, err := app.FindCollectionByNameOrId("workflowExecutions"); err == nil {
		if err := app.Delete(c); err != nil {
			return err
		}
	}
	if c, err := app.FindCollectionByNameOrId("workflows"); err == nil {
		if err := app.Delete(c); err != nil {
			return err
		}
	}
	return nil
}
