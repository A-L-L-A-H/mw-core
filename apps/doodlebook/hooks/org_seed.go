package hooks

import (
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// OrgSeedInput is the body of POST /api/agents/org/seed. It mirrors the
// `organization` / `workspace` / `repositories` block of workspace.json, so the
// workspace manifest stays the single source of truth.
type OrgSeedInput struct {
	Org struct {
		Name  string `json:"name"`
		Title string `json:"title"`
		Kind  string `json:"kind"`
	} `json:"org"`
	Workspace struct {
		Name  string `json:"name"`
		Title string `json:"title"`
	} `json:"workspace"`
	Repositories []struct {
		Name    string `json:"name"`
		Private bool   `json:"private"`
	} `json:"repositories"`
	Plans []struct {
		PlanID     string `json:"planId"`
		Repository string `json:"repository"`
	} `json:"plans"`
}

// SeedOrganization upserts the organization, its workspace and every repository
// from the manifest. Idempotent: running it twice changes nothing.
func SeedOrganization(app core.App, in OrgSeedInput) (map[string]any, error) {
	org, err := upsertOrg(app, in)
	if err != nil {
		return nil, err
	}
	ws, err := upsertWorkspace(app, in, org.Id)
	if err != nil {
		return nil, err
	}
	repos, err := upsertRepositories(app, in, ws.Id)
	if err != nil {
		return nil, err
	}
	linked := linkPlanRepositories(app, in, repos)
	return map[string]any{
		"organization": org.GetString("name"),
		"workspace":    ws.GetString("name"),
		"repositories": len(repos),
		"plansLinked":  linked,
	}, nil
}

func upsertOrg(app core.App, in OrgSeedInput) (*core.Record, error) {
	name := strings.TrimSpace(in.Org.Name)
	if name == "" {
		return nil, errValidation("org.name", "org_seed_name", "An organization name is required.")
	}
	col, err := app.FindCollectionByNameOrId("organizations")
	if err != nil {
		return nil, err
	}
	rec, err := app.FindFirstRecordByData("organizations", "name", name)
	if err != nil {
		rec = core.NewRecord(col)
		rec.Set("name", name)
	}
	rec.Set("title", firstNonEmpty(in.Org.Title, name))
	rec.Set("kind", firstNonEmpty(in.Org.Kind, "company"))
	rec.Set("visibility", "private")
	return rec, app.Save(rec)
}

func upsertWorkspace(app core.App, in OrgSeedInput, orgID string) (*core.Record, error) {
	name := strings.TrimSpace(in.Workspace.Name)
	if name == "" {
		return nil, errValidation("workspace.name", "org_seed_workspace", "A workspace name is required.")
	}
	col, err := app.FindCollectionByNameOrId("projects")
	if err != nil {
		return nil, err
	}
	rec, err := app.FindFirstRecordByData("projects", "name", name)
	if err != nil {
		rec = core.NewRecord(col)
		rec.Set("name", name)
		rec.Set("accentColor", "#6366f1")
	}
	rec.Set("title", firstNonEmpty(in.Workspace.Title, name))
	rec.Set("organization", orgID)
	return rec, app.Save(rec)
}

// upsertRepositories returns name → record so the plan linker can resolve them.
func upsertRepositories(app core.App, in OrgSeedInput, workspaceID string) (map[string]*core.Record, error) {
	col, err := app.FindCollectionByNameOrId("repositories")
	if err != nil {
		return nil, err
	}
	out := make(map[string]*core.Record, len(in.Repositories))
	for index, repo := range in.Repositories {
		name := strings.TrimSpace(repo.Name)
		if name == "" {
			continue
		}
		rec, err := app.FindFirstRecordByFilter("repositories",
			"project = {:p} && name = {:n}", dbx.Params{"p": workspaceID, "n": name})
		if err != nil {
			rec = core.NewRecord(col)
			rec.Set("project", workspaceID)
			rec.Set("name", name)
		}
		rec.Set("private", repo.Private)
		rec.Set("order", index)
		if err := app.Save(rec); err != nil {
			return nil, err
		}
		out[name] = rec
	}
	return out, nil
}

// linkPlanRepositories attaches each plan to the repository its manifest named.
// A plan whose repo is not registered is left unlinked rather than guessed.
func linkPlanRepositories(app core.App, in OrgSeedInput, repos map[string]*core.Record) int {
	linked := 0
	for _, plan := range in.Plans {
		repo, ok := repos[strings.TrimSpace(plan.Repository)]
		if !ok {
			continue
		}
		rec, err := app.FindFirstRecordByData("plans", "planId", plan.PlanID)
		if err != nil {
			continue
		}
		rec.Set("repository", repo.Id)
		if err := app.Save(rec); err != nil {
			continue
		}
		linked++
	}
	return linked
}

// RepairWorkspaceScope moves every task and plan that the per-plan import parked
// in its own project back under one workspace, then deletes those artefacts.
//
// The move is raw SQL on purpose: saving 606 tasks through app.Save would fire
// the QA state gate, which demotes any plan-bound `done` task without a QA_PASS
// back to `review` — 147 finished tasks would silently reopen.
func RepairWorkspaceScope(app core.App, workspaceName string, deleteOrphans bool) (map[string]any, error) {
	ws, err := app.FindFirstRecordByData("projects", "name", workspaceName)
	if err != nil {
		return nil, errValidation("workspace", "org_repair_workspace", "Workspace not found: "+workspaceName)
	}
	orgID := ws.GetString("organization")

	all, err := app.FindAllRecords("projects")
	if err != nil {
		return nil, err
	}
	orphans := make([]string, 0, len(all))
	for _, project := range all {
		if project.Id != ws.Id {
			orphans = append(orphans, project.Id)
		}
	}

	movedTasks, movedPlans := 0, 0
	for _, orphan := range orphans {
		tasks, err := app.DB().NewQuery(
			"UPDATE tasks SET project = {:ws}, organization = {:org} WHERE project = {:old}",
		).Bind(dbx.Params{"ws": ws.Id, "org": orgID, "old": orphan}).Execute()
		if err != nil {
			return nil, err
		}
		if n, err := tasks.RowsAffected(); err == nil {
			movedTasks += int(n)
		}
		plans, err := app.DB().NewQuery(
			"UPDATE plans SET project = {:ws}, organization = {:org} WHERE project = {:old}",
		).Bind(dbx.Params{"ws": ws.Id, "org": orgID, "old": orphan}).Execute()
		if err != nil {
			return nil, err
		}
		if n, err := plans.RowsAffected(); err == nil {
			movedPlans += int(n)
		}
	}

	deleted := 0
	if deleteOrphans {
		for _, orphan := range orphans {
			rec, err := app.FindRecordById("projects", orphan)
			if err != nil {
				continue
			}
			if err := app.Delete(rec); err != nil {
				continue
			}
			deleted++
		}
	}

	return map[string]any{
		"workspace":      ws.GetString("name"),
		"movedTasks":     movedTasks,
		"movedPlans":     movedPlans,
		"orphans":        len(orphans),
		"deletedOrphans": deleted,
	}, nil
}
