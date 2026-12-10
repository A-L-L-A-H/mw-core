package migrations

import (
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

// Organization → workspace (orgs_workspaces). `projects` becomes the workspace
// layer under an organization, plans gain the org/repo they belong to, and a task
// can finally be filed at organization level instead of only inside a project.
const organizationsCollectionID = "pbc_dlbk_organizations"

// organizationKinds separates a real company from a loose org or a personal
// namespace; the UI renders them differently but nothing else branches on it.
var organizationKinds = []string{"company", "org", "personal"}

var organizationVisibilities = []string{"private", "internal", "public"}

// taskScopes is the level a ticket lives at. `workspace` is the default because
// every task written before this migration belonged to exactly one project.
var taskScopes = []string{"organization", "workspace", "repository"}

func init() {
	m.Register(upOrgsWorkspaces, downOrgsWorkspaces)
}

func upOrgsWorkspaces(app core.App) error {
	for _, step := range []func(core.App) error{upOrganizations, upProjectOrg, upPlanOrg, upTaskScope} {
		if err := step(app); err != nil {
			return err
		}
	}
	return nil
}

func downOrgsWorkspaces(app core.App) error {
	if err := downTaskScope(app); err != nil {
		return err
	}
	if err := downPlanOrg(app); err != nil {
		return err
	}
	if err := downProjectOrg(app); err != nil {
		return err
	}
	if c, err := app.FindCollectionByNameOrId("organizations"); err == nil {
		return app.Delete(c)
	}
	return nil
}

func upOrganizations(app core.App) error {
	orgs, err := app.FindCollectionByNameOrId("organizations")
	if err != nil {
		orgs = core.NewBaseCollection("organizations", organizationsCollectionID)
	}
	orgs.ListRule = stringPtr(maintainerRule)
	orgs.ViewRule = stringPtr(maintainerRule)
	orgs.CreateRule = stringPtr(maintainerRule)
	orgs.UpdateRule = stringPtr(maintainerRule)
	orgs.DeleteRule = stringPtr(maintainerRule)

	addFieldIfMissing(&orgs.Fields, &core.TextField{Name: "name", Required: true, Max: 64, Presentable: true})
	addFieldIfMissing(&orgs.Fields, &core.TextField{Name: "title", Required: true, Max: 200, Presentable: true})
	addFieldIfMissing(&orgs.Fields, &core.SelectField{Name: "kind", Values: organizationKinds, MaxSelect: 1})
	addFieldIfMissing(&orgs.Fields, &core.SelectField{Name: "visibility", Values: organizationVisibilities, MaxSelect: 1})
	addFieldIfMissing(&orgs.Fields, &core.TextField{Name: "description", Max: 4000})
	addFieldIfMissing(&orgs.Fields, &core.TextField{Name: "accentColor", Max: 32})
	addFieldIfMissing(&orgs.Fields, &core.FileField{Name: "logo", MaxSelect: 1, MaxSize: 5 << 20, MimeTypes: []string{"image/png", "image/jpeg", "image/svg+xml"}})
	addAutodatesIfMissing(&orgs.Fields)

	if !indexExists(orgs, "idx_dlbk_orgs_name") {
		orgs.AddIndex("idx_dlbk_orgs_name", true, "name", "")
	}
	return app.Save(orgs)
}

// upProjectOrg makes `projects` the workspace layer. The old global unique on
// `name` has to go: two organizations may both own a "web" workspace.
func upProjectOrg(app core.App) error {
	projects, err := app.FindCollectionByNameOrId("projects")
	if err != nil {
		return err
	}
	addFieldIfMissing(&projects.Fields, &core.RelationField{
		Name: "organization", CollectionId: organizationsCollectionID, CascadeDelete: false, MaxSelect: 1,
	})

	kept := make([]string, 0, len(projects.Indexes))
	for _, idx := range projects.Indexes {
		if isSingleColumnUniqueOn(idx, "name") {
			continue
		}
		kept = append(kept, idx)
	}
	projects.Indexes = kept
	if !indexExists(projects, "idx_dlbk_projects_org_name") {
		projects.AddIndex("idx_dlbk_projects_org_name", true, "organization, name", "")
	}
	return app.Save(projects)
}

// upPlanOrg lets a plan be listed per organization and pinned to the repository
// it targets. planId stays the natural key; these are for filtering.
func upPlanOrg(app core.App) error {
	plans, err := app.FindCollectionByNameOrId("plans")
	if err != nil {
		return err
	}
	repos, err := app.FindCollectionByNameOrId("repositories")
	if err != nil {
		return err
	}
	addFieldIfMissing(&plans.Fields, &core.RelationField{
		Name: "organization", CollectionId: organizationsCollectionID, CascadeDelete: false, MaxSelect: 1,
	})
	addFieldIfMissing(&plans.Fields, &core.RelationField{
		Name: "repository", CollectionId: repos.Id, CascadeDelete: false, MaxSelect: 1,
	})
	return app.Save(plans)
}

// upTaskScope adds the level a ticket lives at. `project` stops being required so
// an organization-level ticket can exist; the TaskScope hook in hooks/task_scope.go
// enforces that at least one of organization/project is present.
func upTaskScope(app core.App) error {
	tasks, err := app.FindCollectionByNameOrId("tasks")
	if err != nil {
		return err
	}
	addFieldIfMissing(&tasks.Fields, &core.SelectField{Name: "scope", Values: taskScopes, MaxSelect: 1})
	addFieldIfMissing(&tasks.Fields, &core.RelationField{
		Name: "organization", CollectionId: organizationsCollectionID, CascadeDelete: false, MaxSelect: 1,
	})
	if field := tasks.Fields.GetByName("project"); field != nil {
		if rel, ok := field.(*core.RelationField); ok {
			rel.Required = false
		}
	}
	if !indexExists(tasks, "idx_dlbk_tasks_scope") {
		tasks.AddIndex("idx_dlbk_tasks_scope", false, "scope, status", "")
	}
	if err := app.Save(tasks); err != nil {
		return err
	}
	// Everything stored before this migration belonged to exactly one project.
	_, err = app.DB().NewQuery(
		"UPDATE tasks SET scope = 'workspace' WHERE scope IS NULL OR scope = ''",
	).Execute()
	return err
}

func downTaskScope(app core.App) error {
	tasks, err := app.FindCollectionByNameOrId("tasks")
	if err != nil {
		return err
	}
	tasks.Fields.RemoveByName("scope")
	tasks.Fields.RemoveByName("organization")
	if field := tasks.Fields.GetByName("project"); field != nil {
		if rel, ok := field.(*core.RelationField); ok {
			rel.Required = true
		}
	}
	return app.Save(tasks)
}

func downPlanOrg(app core.App) error {
	plans, err := app.FindCollectionByNameOrId("plans")
	if err != nil {
		return err
	}
	plans.Fields.RemoveByName("organization")
	plans.Fields.RemoveByName("repository")
	return app.Save(plans)
}

func downProjectOrg(app core.App) error {
	projects, err := app.FindCollectionByNameOrId("projects")
	if err != nil {
		return err
	}
	projects.Fields.RemoveByName("organization")
	kept := make([]string, 0, len(projects.Indexes))
	for _, idx := range projects.Indexes {
		if strings.Contains(idx, "idx_dlbk_projects_org_name") {
			continue
		}
		kept = append(kept, idx)
	}
	projects.Indexes = kept
	if !indexExists(projects, "idx_6a9fcox9x4") {
		projects.AddIndex("idx_6a9fcox9x4", true, "name", "")
	}
	return app.Save(projects)
}

func indexExists(collection *core.Collection, name string) bool {
	for _, idx := range collection.Indexes {
		if strings.Contains(idx, name) {
			return true
		}
	}
	return false
}

// isSingleColumnUniqueOn reports whether an index is a UNIQUE over exactly one
// column whose name matches. Used to find the legacy global unique on
// projects.name without depending on PocketBase's generated index name.
func isSingleColumnUniqueOn(idx, column string) bool {
	if !strings.Contains(strings.ToUpper(idx), "UNIQUE") {
		return false
	}
	open := strings.Index(idx, "(")
	if open < 0 {
		return false
	}
	body := idx[open+1:]
	if close := strings.LastIndex(body, ")"); close >= 0 {
		body = body[:close]
	}
	columns := strings.Split(body, ",")
	if len(columns) != 1 {
		return false
	}
	return strings.Contains(columns[0], column)
}
