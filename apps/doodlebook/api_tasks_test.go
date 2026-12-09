package doodlebook

import (
	"net/http"
	"strings"
	"testing"

	"doodlebook/hooks"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
)

func setupMigratedTestApp(t testing.TB) *tests.TestApp {
	app := setupTestApp(t)
	if err := app.RunAppMigrations(); err != nil {
		t.Fatalf("failed to run app migrations: %v", err)
	}
	return app
}

func TestTasksSchemaAndRepositoryRelation(t *testing.T) {
	t.Parallel()

	app := setupMigratedTestApp(t)
	defer app.Cleanup()

	tasksCol, err := app.FindCollectionByNameOrId("tasks")
	if err != nil {
		t.Fatalf("missing tasks collection: %v", err)
	}
	repoField, ok := tasksCol.Fields.GetByName("repository").(*core.RelationField)
	if !ok {
		t.Fatalf("missing repository relation field on tasks")
	}
	if repoField.CollectionId != "pbc_1354398535" {
		t.Fatalf("expected tasks.repository CollectionId pbc_1354398535 (repositories), got %q", repoField.CollectionId)
	}

	if _, err := app.FindCollectionByNameOrId("taskComments"); err != nil {
		t.Fatalf("missing taskComments collection: %v", err)
	}
}

func TestTasksCreateAndSecurityRules(t *testing.T) {
	t.Parallel()

	scenarios := []tests.ApiScenario{
		{
			Name:            "guest cannot create task",
			Method:          http.MethodPost,
			URL:             "/api/collections/tasks/records",
			Body:            strings.NewReader(`{"project":"98k12q3whuqz6bh","author":"j4fpu9osy4a032w","type":"ticket","status":"todo","priority":"medium","title":"Guest task"}`),
			TestAppFactory:  setupMigratedTestApp,
			ExpectedStatus:  400,
			ExpectedContent: []string{`"data":{}`},
		},
		{
			Name:   "banned user cannot create task",
			Method: http.MethodPost,
			URL:    "/api/collections/tasks/records",
			Body:   strings.NewReader(`{"project":"98k12q3whuqz6bh","author":"b2czq1yupxvpcko","type":"ticket","status":"todo","priority":"medium","title":"Banned task"}`),
			Headers: map[string]string{
				"Authorization": getAuthToken(t, "users", "regular4@example.com"),
			},
			TestAppFactory:  setupMigratedTestApp,
			ExpectedStatus:  400,
			ExpectedContent: []string{`"data":{}`},
		},
		{
			Name:   "regular user cannot set maintainer fields on create",
			Method: http.MethodPost,
			URL:    "/api/collections/tasks/records",
			Body:   strings.NewReader(`{"project":"98k12q3whuqz6bh","author":"j4fpu9osy4a032w","assignee":"hfbbr4l156nrcrm","type":"ticket","status":"todo","priority":"medium","title":"Blocked assignee"}`),
			Headers: map[string]string{
				"Authorization": getAuthToken(t, "users", "regular1@example.com"),
			},
			TestAppFactory:  setupMigratedTestApp,
			ExpectedStatus:  400,
			ExpectedContent: []string{`"data":{}`},
		},
		{
			Name:   "regular user can create ticket without maintainer fields",
			Method: http.MethodPost,
			URL:    "/api/collections/tasks/records",
			Body:   strings.NewReader(`{"project":"98k12q3whuqz6bh","author":"j4fpu9osy4a032w","type":"ticket","status":"todo","priority":"medium","title":"User ticket"}`),
			Headers: map[string]string{
				"Authorization": getAuthToken(t, "users", "regular1@example.com"),
			},
			TestAppFactory: setupMigratedTestApp,
			ExpectedStatus: 200,
			ExpectedContent: []string{
				`"id":"98k12q3whuqz6bh-1"`,
				`"title":"User ticket"`,
			},
		},
		{
			Name:   "maintainer can create task linked to repository in same project",
			Method: http.MethodPost,
			URL:    "/api/collections/tasks/records",
			Body:   strings.NewReader(`{"project":"kbsa9ch7hwyx0ck","repository":"dl5gidqxfdkqyhg","author":"hfbbr4l156nrcrm","type":"task","status":"in_progress","priority":"high","title":"Maintainer task"}`),
			Headers: map[string]string{
				"Authorization": getAuthToken(t, "users", "test@example.com"),
			},
			TestAppFactory: setupMigratedTestApp,
			ExpectedStatus: 200,
			ExpectedContent: []string{
				`"id":"kbsa9ch7hwyx0ck-1"`,
				`"repository":"dl5gidqxfdkqyhg"`,
			},
		},
		{
			Name:   "reject repository from different project",
			Method: http.MethodPost,
			URL:    "/api/collections/tasks/records",
			Body:   strings.NewReader(`{"project":"98k12q3whuqz6bh","repository":"dl5gidqxfdkqyhg","author":"hfbbr4l156nrcrm","type":"task","status":"todo","priority":"low","title":"Wrong repo"}`),
			Headers: map[string]string{
				"Authorization": getAuthToken(t, "users", "test@example.com"),
			},
			TestAppFactory: setupMigratedTestApp,
			ExpectedStatus: 400,
			ExpectedContent: []string{
				`"repository":{"code":"validation_repository_project_mismatch"`,
			},
		},
	}

	for _, scenario := range scenarios {
		scenario.Test(t)
	}
}

func TestTasksUpdateRestrictionsAndCommitAutoClose(t *testing.T) {
	t.Parallel()

	app := setupMigratedTestApp(t)
	defer app.Cleanup()

	user, err := app.FindAuthRecordByEmail("users", "regular1@example.com")
	if err != nil {
		t.Fatal(err)
	}
	tasksCol, _ := app.FindCollectionByNameOrId("tasks")
	task := core.NewRecord(tasksCol)
	task.Set("project", "kbsa9ch7hwyx0ck")
	task.Set("author", user.Id)
	task.Set("type", "ticket")
	task.Set("status", "todo")
	task.Set("priority", "medium")
	task.Set("title", "Original title")
	if err := app.Save(task); err != nil {
		t.Fatal(err)
	}

	// commit reference auto-link and auto-close
	hooks.ProcessCommitTaskReferences(app, "kbsa9ch7hwyx0ck", "dl5gidqxfdkqyhg", "abc1234deadbeef", "fixes #1 in git commit")

	updated, err := app.FindRecordById("tasks", task.Id)
	if err != nil {
		t.Fatal(err)
	}
	if updated.GetString("status") != "done" {
		t.Fatalf("expected status done after fixes #1, got %q", updated.GetString("status"))
	}
	if updated.GetString("commitRef") != "abc1234deadbeef" {
		t.Fatalf("expected commitRef abc1234deadbeef, got %q", updated.GetString("commitRef"))
	}
	if updated.GetString("repository") != "dl5gidqxfdkqyhg" {
		t.Fatalf("expected repository dl5gidqxfdkqyhg, got %q", updated.GetString("repository"))
	}

	// test non-maintainer update restrictions + taskComments via HTTP API
	scenarios := []tests.ApiScenario{
		{
			Name:   "regular user cannot change status or priority on their own task",
			Method: http.MethodPatch,
			URL:    "/api/collections/tasks/records/" + task.Id,
			Body:   strings.NewReader(`{"status":"done","priority":"urgent"}`),
			Headers: map[string]string{
				"Authorization": getAuthToken(t, "users", "regular1@example.com"),
			},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return setupMigratedTaskSeedApp(t) },
			ExpectedStatus:  404,
			ExpectedContent: []string{`"data":{}`},
		},
		{
			Name:   "regular user can update title on their own task",
			Method: http.MethodPatch,
			URL:    "/api/collections/tasks/records/kbsa9ch7hwyx0ck-1",
			Body:   strings.NewReader(`{"title":"Updated title"}`),
			Headers: map[string]string{
				"Authorization": getAuthToken(t, "users", "regular1@example.com"),
			},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return setupMigratedTaskSeedApp(t) },
			ExpectedStatus:  200,
			ExpectedContent: []string{`"title":"Updated title"`},
		},
		{
			Name:   "regular user can comment on a task",
			Method: http.MethodPost,
			URL:    "/api/collections/taskComments/records",
			Body:   strings.NewReader(`{"task":"kbsa9ch7hwyx0ck-1","author":"j4fpu9osy4a032w","content":"Looks good!"}`),
			Headers: map[string]string{
				"Authorization": getAuthToken(t, "users", "regular1@example.com"),
			},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return setupMigratedTaskSeedApp(t) },
			ExpectedStatus:  200,
			ExpectedContent: []string{`"content":"Looks good!"`},
		},
	}

	for _, scenario := range scenarios {
		scenario.Test(t)
	}
}

func setupMigratedTaskSeedApp(t testing.TB) *tests.TestApp {
	app := setupMigratedTestApp(t)
	user, err := app.FindAuthRecordByEmail("users", "regular1@example.com")
	if err != nil {
		t.Fatal(err)
	}
	tasksCol, _ := app.FindCollectionByNameOrId("tasks")
	task := core.NewRecord(tasksCol)
	task.Set("project", "kbsa9ch7hwyx0ck")
	task.Set("author", user.Id)
	task.Set("type", "ticket")
	task.Set("status", "todo")
	task.Set("priority", "medium")
	task.Set("title", "Seeded task")
	if err := app.Save(task); err != nil {
		t.Fatal(err)
	}
	return app
}
