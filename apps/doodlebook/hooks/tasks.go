package hooks

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	validation "ganigeorgiev.com/pocketbase/ozzo-validation/v4"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
	"github.com/spf13/cast"
)

const noAutoincrementTaskKey = "@noAutoincrementTask"

// Tasks registers all task/ticket related behaviors.
func Tasks(app core.App) {
	autoincrementTaskId(app)
	taskSameProjectConstraints(app)
	taskWorkflowTriggers(app)
}

// autoincrementTaskId sets an auto-incremented {projectId}-{number} id for
// newly created task records, based on projects.tasksCounter.
func autoincrementTaskId(app core.App) {
	app.OnRecordCreate("tasks").Bind(&hook.Handler[*core.RecordEvent]{
		Priority: 999,
		Func: func(e *core.RecordEvent) error {
			if e.Record.GetBool(noAutoincrementTaskKey) {
				return e.Next()
			}

			return e.App.RunInTransaction(func(txApp core.App) error {
				originalApp := e.App
				defer func() { e.App = originalApp }()
				e.App = txApp

				projectId := e.Record.GetString("project")
				// An organization-level task has no project, so it draws its id from
				// the organization's own counter. tasks.id requires `<owner>-<number>`,
				// which rules out a random id.
				if projectId == "" {
					orgId := e.Record.GetString("organization")
					org, err := txApp.FindRecordById("organizations", orgId)
					if err != nil {
						return errors.New("missing or invalid organization")
					}
					next := org.GetInt("tasksCounter") + 1
					org.Set("tasksCounter", next)
					if err := txApp.Save(org); err != nil {
						return fmt.Errorf("failed to increment organization's tasksCounter: %w", err)
					}
					e.Record.Set("id", org.Id+"-"+strconv.Itoa(next))
					return e.Next()
				}
				project, err := txApp.FindRecordById("projects", projectId)
				if err != nil {
					return errors.New("missing or invalid project")
				}

				nextCounter := project.GetInt("tasksCounter") + 1
				project.Set("tasksCounter", nextCounter)
				if err := txApp.Save(project); err != nil {
					return fmt.Errorf("failed to increment project's tasksCounter: %w", err)
				}

				e.Record.Set("id", project.Id+"-"+strconv.Itoa(nextCounter))
				return e.Next()
			})
		},
	})
}

// taskSameProjectConstraints ensures milestone, repository, discussion and
// labels referenced by a task all belong to the same project.
func taskSameProjectConstraints(app core.App) {
	app.OnRecordValidate("tasks").BindFunc(func(e *core.RecordEvent) error {
		projectId := e.Record.GetString("project")
		if projectId == "" {
			return e.Next()
		}

		for field, collection := range map[string]string{
			"milestone":   "milestones",
			"repository":  "repositories",
			"discussion":  "discussions",
		} {
			relId := e.Record.GetString(field)
			if relId == "" {
				continue
			}

			// discussions don't have a direct project field (only via category)
			var relProjectId string
			if field == "discussion" {
				discussion, err := e.App.FindRecordById("discussions", relId)
				if err != nil {
					return fmt.Errorf("failed to fetch task discussion: %w", err)
				}
				category, err := e.App.FindRecordById("categories", discussion.GetString("category"))
				if err != nil {
					return err
				}
				relProjectId = category.GetString("project")
			} else {
				rel, err := e.App.FindRecordById(collection, relId)
				if err != nil {
					return fmt.Errorf("failed to fetch task %s: %w", field, err)
				}
				relProjectId = rel.GetString("project")
			}

			if relProjectId != "" && relProjectId != projectId {
				return validationFieldError(field, "The "+field+" must be from the same project as the task.")
			}
		}

		labelIds := e.Record.GetStringSlice("labels")
		if len(labelIds) > 0 {
			labels, err := e.App.FindRecordsByIds("labels", labelIds)
			if err != nil {
				return err
			}
			for _, label := range labels {
				if label.GetString("project") != projectId {
					return validationFieldError("labels", "The label must be from the same project as the task.")
				}
			}
		}

		return e.Next()
	})
}

// taskWorkflowTriggers emits workflow events on task create/status changes.
func taskWorkflowTriggers(app core.App) {
	app.OnRecordAfterCreateSuccess("tasks").BindFunc(func(e *core.RecordEvent) error {
		EmitWorkflowEvent(e.App, "task_created", map[string]any{
			"taskId":    e.Record.Id,
			"project":   e.Record.GetString("project"),
			"title":     e.Record.GetString("title"),
			"type":      e.Record.GetString("type"),
			"status":    e.Record.GetString("status"),
			"priority":  e.Record.GetString("priority"),
			"assignee":  e.Record.GetString("assignee"),
			"author":    e.Record.GetString("author"),
		})
		return e.Next()
	})

	app.OnRecordAfterUpdateSuccess("tasks").BindFunc(func(e *core.RecordEvent) error {
		oldStatus := ""
		if e.Record.Original() != nil {
			oldStatus = cast.ToString(e.Record.Original().Get("status"))
		}
		if oldStatus != e.Record.GetString("status") {
			EmitWorkflowEvent(e.App, "task_status_changed", map[string]any{
				"taskId":    e.Record.Id,
				"project":   e.Record.GetString("project"),
				"title":     e.Record.GetString("title"),
				"oldStatus": oldStatus,
				"status":    e.Record.GetString("status"),
				"assignee":  e.Record.GetString("assignee"),
			})
		}
		return e.Next()
	})
}

func validationFieldError(field, msg string) error {
	return validation.Errors{
		field: validation.NewError("validation_"+field+"_project_mismatch", msg),
	}
}

var commitTaskRefRegex = regexp.MustCompile(`(?i)\b(fixes|closes|resolves|ref|task)\s+#([0-9]+)\b`)

// ProcessCommitTaskReferences inspects a commit message for references such as
// `fixes #12` or `ref #12`, updates `commitRef`, and marks closing refs as `done`.
func ProcessCommitTaskReferences(app core.App, projectId, repoId, commitHash, commitMessage string) {
	if projectId == "" || commitMessage == "" {
		return
	}
	if _, err := app.FindCachedCollectionByNameOrId("tasks"); err != nil {
		return
	}

	matches := commitTaskRefRegex.FindAllStringSubmatch(commitMessage, -1)
	for _, m := range matches {
		if len(m) < 3 {
			continue
		}
		keyword := strings.ToLower(m[1])
		taskId := projectId + "-" + m[2]

		task, err := app.FindRecordById("tasks", taskId)
		if err != nil {
			continue
		}

		changed := false
		if commitHash != "" && task.GetString("commitRef") != commitHash {
			task.Set("commitRef", commitHash)
			changed = true
		}
		if repoId != "" && task.GetString("repository") == "" {
			task.Set("repository", repoId)
			changed = true
		}
		if (keyword == "fixes" || keyword == "closes" || keyword == "resolves") && task.GetString("status") != "done" {
			task.Set("status", "done")
			changed = true
		}

		if changed {
			if err := app.Save(task); err != nil {
				app.Logger().Warn("Failed to update task from commit ref", "task", taskId, "error", err)
			}
		}
	}
}
