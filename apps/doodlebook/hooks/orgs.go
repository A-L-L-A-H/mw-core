package hooks

import (
	"encoding/json"
	"net/http"
	"strings"

	validation "ganigeorgiev.com/pocketbase/ozzo-validation/v4"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func errValidation(field, code, message string) error {
	return validation.Errors{field: validation.NewError(code, message)}
}

// Organizations exposes the org → workspace → repository tree the UI navigates.
// Reads are open to any signed-in role; seeding and repair are owner-only because
// they rewrite the shape of every task in the instance.
func Organizations(app core.App) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.GET("/api/orgs", func(e *core.RequestEvent) error {
			if !HasMinRole(ResolveRequestRole(e, e.Request.URL.Query().Get("project")), "viewer") {
				return e.ForbiddenError("Sign in required.", nil)
			}
			tree, err := OrgTree(e.App)
			if err != nil {
				return e.InternalServerError("failed to read organizations", err)
			}
			return e.JSON(http.StatusOK, map[string]any{"organizations": tree})
		})

		se.Router.GET("/api/org/tree", func(e *core.RequestEvent) error {
			if !HasMinRole(ResolveRequestRole(e, e.Request.URL.Query().Get("project")), "viewer") {
				return e.ForbiddenError("Sign in required.", nil)
			}
			orgs, err := e.App.FindAllRecords("organizations")
			if err != nil {
				return e.InternalServerError("failed to read organizations", err)
			}
			projects, err := e.App.FindAllRecords("projects")
			if err != nil {
				return e.InternalServerError("failed to read workspaces", err)
			}
			orgNames := make(map[string]string, len(orgs))
			for _, org := range orgs {
				orgNames[org.Id] = org.GetString("name")
			}
			workspaces := make([]map[string]any, 0, len(projects))
			for _, project := range projects {
				orgID := project.GetString("organization")
				workspaces = append(workspaces, map[string]any{
					"id": project.Id, "name": project.GetString("name"),
					"organization": orgID, "organizationName": orgNames[orgID],
				})
			}
			flat := make([]map[string]any, 0, len(orgs))
			for _, org := range orgs {
				flat = append(flat, map[string]any{"id": org.Id, "name": org.GetString("name")})
			}
			return e.JSON(http.StatusOK, map[string]any{
				"organizations": flat, "workspaces": workspaces,
			})
		})

		se.Router.POST("/api/agents/org/seed", func(e *core.RequestEvent) error {
			if !HasMinRole(ResolveRequestRole(e, ""), "owner") {
				return e.ForbiddenError("Owner role required to seed an organization.", nil)
			}
			var body OrgSeedInput
			if err := e.BindBody(&body); err != nil {
				return e.BadRequestError("invalid seed body", err)
			}
			result, err := SeedOrganization(e.App, body)
			if err != nil {
				return e.BadRequestError(err.Error(), nil)
			}
			return e.JSON(http.StatusOK, map[string]any{"result": result})
		})

		se.Router.GET("/api/agents/evidence/export", func(e *core.RequestEvent) error {
			if !HasMinRole(ResolveRequestRole(e, e.Request.URL.Query().Get("project")), "viewer") {
				return e.ForbiddenError("Sign in required.", nil)
			}
			recs, err := e.App.FindRecordsByFilter("agentEvents", "kind = 'plan.evidence'", "-created", 1000, 0)
			if err != nil {
				return e.InternalServerError("failed to read evidence archive", err)
			}
			out := make([]map[string]any, 0, len(recs))
			for _, rec := range recs {
				var payload map[string]any
				if json.Unmarshal([]byte(rec.GetString("payload")), &payload) == nil {
					doc, _ := payload["document"].(map[string]any)
					if doc != nil {
						out = append(out, doc)
					}
				}
			}
			return e.JSON(http.StatusOK, map[string]any{"documents": out})
		})

		se.Router.POST("/api/agents/evidence/import", func(e *core.RequestEvent) error {
			if !HasMinRole(ResolveRequestRole(e, ""), "owner") {
				return e.ForbiddenError("Owner role required to import evidence.", nil)
			}
			var body struct {
				Root string `json:"root"`
			}
			if err := e.BindBody(&body); err != nil {
				return e.BadRequestError("invalid import body", err)
			}
			root := strings.TrimSpace(body.Root)
			if root == "" {
				root = PlanRoot()
			}
			result, err := ImportEvidence(e.App, root)
			if err != nil {
				return e.InternalServerError("evidence import failed", err)
			}
			return e.JSON(http.StatusOK, map[string]any{"result": result})
		})

		se.Router.POST("/api/agents/org/repair", func(e *core.RequestEvent) error {
			if !HasMinRole(ResolveRequestRole(e, ""), "owner") {
				return e.ForbiddenError("Owner role required to repair the workspace.", nil)
			}
			var body struct {
				Workspace     string `json:"workspace"`
				DeleteOrphans bool   `json:"deleteOrphans"`
			}
			if err := e.BindBody(&body); err != nil {
				return e.BadRequestError("invalid repair body", err)
			}
			result, err := RepairWorkspaceScope(e.App, strings.TrimSpace(body.Workspace), body.DeleteOrphans)
			if err != nil {
				return e.BadRequestError(err.Error(), nil)
			}
			return e.JSON(http.StatusOK, map[string]any{"result": result})
		})

		return se.Next()
	})
}

// OrgTree returns organizations with their workspaces and per-workspace counts.
// Counts are computed in memory: a single instance holds a handful of orgs, and
// this avoids a query per workspace.
func OrgTree(app core.App) ([]map[string]any, error) {
	orgs, err := app.FindAllRecords("organizations")
	if err != nil {
		return nil, err
	}
	projects, err := app.FindAllRecords("projects")
	if err != nil {
		return nil, err
	}
	repos, err := app.FindAllRecords("repositories")
	if err != nil {
		return nil, err
	}
	tasks, err := app.FindAllRecords("tasks")
	if err != nil {
		return nil, err
	}
	plans, err := app.FindAllRecords("plans")
	if err != nil {
		return nil, err
	}

	repoByProject := map[string][]map[string]any{}
	for _, repo := range repos {
		pid := repo.GetString("project")
		repoByProject[pid] = append(repoByProject[pid], map[string]any{
			"id": repo.Id, "name": repo.GetString("name"), "private": repo.GetBool("private"),
		})
	}
	tasksByProject, plansByProject := countBy(tasks, "project"), countBy(plans, "project")

	workspaces := map[string][]map[string]any{}
	for _, project := range projects {
		orgID := project.GetString("organization")
		workspaces[orgID] = append(workspaces[orgID], map[string]any{
			"id": project.Id, "name": project.GetString("name"), "title": project.GetString("title"),
			"repositories": repoByProject[project.Id],
			"tasks":        tasksByProject[project.Id],
			"plans":        plansByProject[project.Id],
		})
	}

	out := make([]map[string]any, 0, len(orgs))
	for _, org := range orgs {
		out = append(out, map[string]any{
			"id": org.Id, "name": org.GetString("name"), "title": org.GetString("title"),
			"kind": org.GetString("kind"), "workspaces": workspaces[org.Id],
		})
	}
	return out, nil
}

func countBy(records []*core.Record, field string) map[string]int {
	out := make(map[string]int, len(records))
	for _, rec := range records {
		out[rec.GetString(field)]++
	}
	return out
}
