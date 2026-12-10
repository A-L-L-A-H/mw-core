package hooks

import (
	"strings"

	validation "ganigeorgiev.com/pocketbase/ozzo-validation/v4"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// TaskScope enforces the level a ticket lives at. `tasks.project` stopped being
// required in migration 1794000017 so an organization-level ticket can exist;
// this hook is what keeps that freedom from becoming an unlabelled orphan.
//
//	organization  organization set, project empty
//	workspace     project set, repository empty
//	repository    project and repository set
//
// Every case also backfills `organization` from the project, so an org-wide
// board query never has to join through projects.
func TaskScope(app core.App) {
	validate := func(e *core.RecordEvent) error {
		if err := applyTaskScope(e.App, e.Record); err != nil {
			return err
		}
		return e.Next()
	}
	app.OnRecordCreate("tasks").BindFunc(validate)
	app.OnRecordUpdate("tasks").BindFunc(validate)
}

func applyTaskScope(app core.App, rec *core.Record) error {
	scope := strings.TrimSpace(rec.GetString("scope"))
	if scope == "" {
		scope = "workspace"
	}
	orgID := rec.GetString("organization")
	projectID := rec.GetString("project")
	repoID := rec.GetString("repository")

	switch scope {
	case "organization":
		if orgID == "" {
			orgID = orgOfProject(app, projectID)
		}
		if orgID == "" {
			return validation.Errors{
				"organization": validation.NewError("task_scope_org", "An organization-level task needs an organization."),
			}
		}
	case "workspace":
		if projectID == "" {
			return validation.Errors{
				"project": validation.NewError("task_scope_workspace", "A workspace-level task needs a project."),
			}
		}
		orgID = firstNonEmpty(orgID, orgOfProject(app, projectID))
	case "repository":
		if projectID == "" || repoID == "" {
			return validation.Errors{
				"repository": validation.NewError("task_scope_repository", "A repository-level task needs a project and a repository."),
			}
		}
		orgID = firstNonEmpty(orgID, orgOfProject(app, projectID))
	default:
		return validation.Errors{
			"scope": validation.NewError("task_scope_unknown", "Unknown task scope: "+scope),
		}
	}

	rec.Set("scope", scope)
	if orgID != "" {
		rec.Set("organization", orgID)
	}
	return nil
}

// orgOfProject resolves the organization a workspace belongs to, or "" when the
// project is missing or still unassigned.
func orgOfProject(app core.App, projectID string) string {
	if projectID == "" {
		return ""
	}
	project, err := app.FindRecordById("projects", projectID)
	if err != nil {
		return ""
	}
	return project.GetString("organization")
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
