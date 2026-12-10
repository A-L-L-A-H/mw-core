package doodlebook

import (
	"testing"

	"doodlebook/hooks"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// seedOrgWorkspace creates the three records the scope matrix needs: an
// organization, a workspace under it, and one repository in that workspace.
func seedOrgWorkspace(t testing.TB, app core.App) (orgID, projectID, repoID string) {
	t.Helper()

	orgCol, err := app.FindCollectionByNameOrId("organizations")
	if err != nil {
		t.Fatalf("missing organizations collection: %v", err)
	}
	org := core.NewRecord(orgCol)
	org.Set("name", "scope-test-org")
	org.Set("title", "Scope Test Org")
	org.Set("kind", "company")
	if err := app.Save(org); err != nil {
		t.Fatalf("save org: %v", err)
	}

	projCol, err := app.FindCollectionByNameOrId("projects")
	if err != nil {
		t.Fatalf("missing projects collection: %v", err)
	}
	project := core.NewRecord(projCol)
	project.Set("name", "scope-test-ws")
	project.Set("title", "Scope Test Workspace")
	project.Set("accentColor", "#6366f1")
	project.Set("organization", org.Id)
	if err := app.Save(project); err != nil {
		t.Fatalf("save project: %v", err)
	}

	repoCol, err := app.FindCollectionByNameOrId("repositories")
	if err != nil {
		t.Fatalf("missing repositories collection: %v", err)
	}
	repo := core.NewRecord(repoCol)
	repo.Set("project", project.Id)
	repo.Set("name", "scope-test-repo")
	if err := app.Save(repo); err != nil {
		t.Fatalf("save repository: %v", err)
	}

	return org.Id, project.Id, repo.Id
}

// TestTaskScopeMatrix pins the rule migration 1794000017 unlocked: `project` is
// optional now, so this hook is the only thing stopping an unlabelled task.
func TestTaskScopeMatrix(t *testing.T) {
	app := setupMigratedTestApp(t)
	defer app.Cleanup()

	orgID, projectID, repoID := seedOrgWorkspace(t, app)
	tasksCol, err := app.FindCollectionByNameOrId("tasks")
	if err != nil {
		t.Fatalf("missing tasks collection: %v", err)
	}
	if field := tasksCol.Fields.GetByName("project"); field != nil {
		if rel, ok := field.(*core.RelationField); ok && rel.Required {
			t.Fatalf("migration 1794000017 did not clear project.Required")
		}
	}

	cases := []struct {
		name         string
		scope        string
		organization string
		project      string
		repository   string
		wantErr      bool
		wantOrg      string
	}{
		{name: "organization level", scope: "organization", organization: orgID, wantOrg: orgID},
		{name: "organization without org", scope: "organization", wantErr: true},
		{name: "workspace level derives org", scope: "workspace", project: projectID, wantOrg: orgID},
		{name: "workspace without project", scope: "workspace", wantErr: true},
		{name: "repository level", scope: "repository", project: projectID, repository: repoID, wantOrg: orgID},
		{name: "repository without repo", scope: "repository", project: projectID, wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			task := core.NewRecord(tasksCol)
			task.Set("title", "Scope case "+tc.name)
			task.Set("type", "task")
			task.Set("status", "todo")
			task.Set("priority", "low")
			task.Set("author", testProofAuthor)
			task.Set("scope", tc.scope)
			if tc.organization != "" {
				task.Set("organization", tc.organization)
			}
			if tc.project != "" {
				task.Set("project", tc.project)
			}
			if tc.repository != "" {
				task.Set("repository", tc.repository)
			}

			err := app.Save(task)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected %q to be rejected", tc.name)
				}
				return
			}
			if err != nil {
				t.Fatalf("expected %q to be accepted, got %v", tc.name, err)
			}
			if got := task.GetString("organization"); got != tc.wantOrg {
				t.Fatalf("organization = %q, want %q", got, tc.wantOrg)
			}
			if got := task.GetString("scope"); got != tc.scope {
				t.Fatalf("scope = %q, want %q", got, tc.scope)
			}
		})
	}
}

// TestOrgTreeCounts checks the tree endpoint reports one workspace with its
// repositories and counters, which is what the Organization page renders.
func TestOrgTreeCounts(t *testing.T) {
	app := setupMigratedTestApp(t)
	defer app.Cleanup()

	seedOrgWorkspace(t, app)

	tree, err := hooks.OrgTree(app)
	if err != nil {
		t.Fatalf("orgTree: %v", err)
	}
	if len(tree) == 0 {
		t.Fatal("expected at least one organization")
	}
	workspaces, ok := tree[0]["workspaces"].([]map[string]any)
	if !ok || len(workspaces) == 0 {
		t.Fatalf("expected workspaces in the tree, got %v", tree[0]["workspaces"])
	}
	repos, ok := workspaces[0]["repositories"].([]map[string]any)
	if !ok || len(repos) == 0 {
		t.Fatalf("expected repositories under the workspace, got %v", workspaces[0]["repositories"])
	}
}
