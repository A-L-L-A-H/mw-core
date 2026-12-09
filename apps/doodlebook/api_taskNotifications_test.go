package doodlebook

import (
	"net/http"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
)

func TestTaskNotificationsList(t *testing.T) {
	t.Parallel()

	scenarios := []tests.ApiScenario{
		{
			Name:           "guest",
			Method:         http.MethodGet,
			URL:            "/api/collections/taskNotifications/records",
			TestAppFactory: setupTestApp,
			BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
				if err := stubTaskNotifications(app); err != nil {
					t.Fatal(err)
				}
				app.ResetEventCalls()
			},
			ExpectedStatus: 200,
			ExpectedContent: []string{`"totalItems":0`},
			ExpectedEvents: map[string]int{"*": 0, "OnRecordsListRequest": 1},
		},
		{
			Name:           "regular user without notifications",
			Method:         http.MethodGet,
			URL:            "/api/collections/taskNotifications/records",
			TestAppFactory: setupTestApp,
			Headers:        map[string]string{"Authorization": getAuthToken(t, "users", "regular2@example.com")},
			BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
				if err := stubTaskNotifications(app); err != nil {
					t.Fatal(err)
				}
				app.ResetEventCalls()
			},
			ExpectedStatus: 200,
			ExpectedContent: []string{`"totalItems":0`},
			ExpectedEvents: map[string]int{"*": 0, "OnRecordsListRequest": 1},
		},
		{
			Name:           "regular user with notifications",
			Method:         http.MethodGet,
			URL:            "/api/collections/taskNotifications/records",
			TestAppFactory: setupTestApp,
			Headers:        map[string]string{"Authorization": getAuthToken(t, "users", "regular1@example.com")},
			BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
				if err := stubTaskNotifications(app); err != nil {
					t.Fatal(err)
				}
				app.ResetEventCalls()
			},
			ExpectedStatus: 200,
			ExpectedContent: []string{`"totalItems":2`, `"id":"` + strings.Repeat("a", 15) + `"`, `"id":"` + strings.Repeat("b", 15) + `"`},
			ExpectedEvents: map[string]int{"*": 0, "OnRecordsListRequest": 1, "OnRecordEnrich": 2},
		},
		{
			Name:           "maintainer without notifications",
			Method:         http.MethodGet,
			URL:            "/api/collections/taskNotifications/records",
			TestAppFactory: setupTestApp,
			Headers:        map[string]string{"Authorization": getAuthToken(t, "users", "test2@example.com")},
			BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
				if err := stubTaskNotifications(app); err != nil {
					t.Fatal(err)
				}
				app.ResetEventCalls()
			},
			ExpectedStatus: 200,
			ExpectedContent: []string{`"totalItems":0`},
			ExpectedEvents: map[string]int{"*": 0, "OnRecordsListRequest": 1},
		},
		{
			Name:           "maintainer with notifications",
			Method:         http.MethodGet,
			URL:            "/api/collections/taskNotifications/records",
			TestAppFactory: setupTestApp,
			Headers:        map[string]string{"Authorization": getAuthToken(t, "users", "test@example.com")},
			BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
				if err := stubTaskNotifications(app); err != nil {
					t.Fatal(err)
				}
				app.ResetEventCalls()
			},
			ExpectedStatus: 200,
			ExpectedContent: []string{`"totalItems":1`, `"id":"` + strings.Repeat("c", 15) + `"`},
			ExpectedEvents: map[string]int{"*": 0, "OnRecordsListRequest": 1, "OnRecordEnrich": 1},
		},
	}

	for _, scenario := range scenarios {
		scenario.Test(t)
	}
}

func TestTaskNotificationView(t *testing.T) {
	t.Parallel()

	scenarios := []tests.ApiScenario{
		{
			Name:           "guest",
			Method:         http.MethodGet,
			URL:            "/api/collections/taskNotifications/records/" + strings.Repeat("a", 15),
			TestAppFactory: setupTestApp,
			BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
				if err := stubTaskNotifications(app); err != nil {
					t.Fatal(err)
				}
				app.ResetEventCalls()
			},
			ExpectedStatus:  404,
			ExpectedContent: []string{`"data":{}`},
			ExpectedEvents:  map[string]int{"*": 0},
		},
		{
			Name:           "regular user accessing another user notification",
			Method:         http.MethodGet,
			URL:            "/api/collections/taskNotifications/records/" + strings.Repeat("a", 15),
			TestAppFactory: setupTestApp,
			Headers:        map[string]string{"Authorization": getAuthToken(t, "users", "regular2@example.com")},
			BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
				if err := stubTaskNotifications(app); err != nil {
					t.Fatal(err)
				}
				app.ResetEventCalls()
			},
			ExpectedStatus:  404,
			ExpectedContent: []string{`"data":{}`},
			ExpectedEvents:  map[string]int{"*": 0},
		},
		{
			Name:           "regular user accessing their own notification",
			Method:         http.MethodGet,
			URL:            "/api/collections/taskNotifications/records/" + strings.Repeat("a", 15),
			TestAppFactory: setupTestApp,
			Headers:        map[string]string{"Authorization": getAuthToken(t, "users", "regular1@example.com")},
			BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
				if err := stubTaskNotifications(app); err != nil {
					t.Fatal(err)
				}
				app.ResetEventCalls()
			},
			ExpectedStatus: 200,
			ExpectedContent: []string{`"id":"` + strings.Repeat("a", 15) + `"`},
			ExpectedEvents:  map[string]int{"*": 0, "OnRecordViewRequest": 1, "OnRecordEnrich": 1},
		},
		{
			Name:           "maintainer accessing another user notification",
			Method:         http.MethodGet,
			URL:            "/api/collections/taskNotifications/records/" + strings.Repeat("c", 15),
			TestAppFactory: setupTestApp,
			Headers:        map[string]string{"Authorization": getAuthToken(t, "users", "test2@example.com")},
			BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
				if err := stubTaskNotifications(app); err != nil {
					t.Fatal(err)
				}
				app.ResetEventCalls()
			},
			ExpectedStatus:  404,
			ExpectedContent: []string{`"data":{}`},
			ExpectedEvents:  map[string]int{"*": 0},
		},
		{
			Name:           "maintainer accessing their own notification",
			Method:         http.MethodGet,
			URL:            "/api/collections/taskNotifications/records/" + strings.Repeat("c", 15),
			TestAppFactory: setupTestApp,
			Headers:        map[string]string{"Authorization": getAuthToken(t, "users", "test@example.com")},
			BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
				if err := stubTaskNotifications(app); err != nil {
					t.Fatal(err)
				}
				app.ResetEventCalls()
			},
			ExpectedStatus: 200,
			ExpectedContent: []string{`"id":"` + strings.Repeat("c", 15) + `"`},
			ExpectedEvents:  map[string]int{"*": 0, "OnRecordViewRequest": 1, "OnRecordEnrich": 1},
		},
	}

	for _, scenario := range scenarios {
		scenario.Test(t)
	}
}

func TestTaskNotificationCreate(t *testing.T) {
	t.Parallel()

	scenarios := []tests.ApiScenario{
		{
			Name:   "guest",
			Method: http.MethodPost,
			URL:    "/api/collections/taskNotifications/records",
			Body:   strings.NewReader(`{"task":"kbsa9ch7hwyx0ck-1","user":"j4fpu9osy4a032w","reason":"assigned"}`),
			TestAppFactory:  setupTestApp,
			ExpectedStatus:  403,
			ExpectedContent: []string{`"data":{}`},
			ExpectedEvents:  map[string]int{"*": 0},
		},
		{
			Name:   "regular user",
			Method: http.MethodPost,
			URL:    "/api/collections/taskNotifications/records",
			Body:   strings.NewReader(`{"task":"kbsa9ch7hwyx0ck-1","user":"j4fpu9osy4a032w","reason":"assigned"}`),
			TestAppFactory: setupTestApp,
			Headers:       map[string]string{"Authorization": getAuthToken(t, "users", "regular1@example.com")},
			ExpectedStatus:  403,
			ExpectedContent: []string{`"data":{}`},
			ExpectedEvents:  map[string]int{"*": 0},
		},
		{
			Name:   "maintainer",
			Method: http.MethodPost,
			URL:    "/api/collections/taskNotifications/records",
			Body:   strings.NewReader(`{"task":"kbsa9ch7hwyx0ck-1","user":"hfbbr4l156nrcrm","reason":"assigned"}`),
			TestAppFactory: setupTestApp,
			Headers:       map[string]string{"Authorization": getAuthToken(t, "users", "test@example.com")},
			ExpectedStatus:  403,
			ExpectedContent: []string{`"data":{}`},
			ExpectedEvents:  map[string]int{"*": 0},
		},
	}

	for _, scenario := range scenarios {
		scenario.Test(t)
	}
}

func TestTaskNotificationUpdate(t *testing.T) {
	t.Parallel()

	scenarios := []tests.ApiScenario{
		{
			Name:           "guest",
			Method:         http.MethodPatch,
			URL:            "/api/collections/taskNotifications/records/" + strings.Repeat("a", 15),
			TestAppFactory: setupTestApp,
			BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
				if err := stubTaskNotifications(app); err != nil {
					t.Fatal(err)
				}
				app.ResetEventCalls()
			},
			ExpectedStatus:  404,
			ExpectedContent: []string{`"data":{}`},
			ExpectedEvents:  map[string]int{"*": 0},
		},
		{
			Name:   "regular user updating another user notification",
			Method: http.MethodPatch,
			URL:    "/api/collections/taskNotifications/records/" + strings.Repeat("a", 15),
			Body:   strings.NewReader(`{"read":true}`),
			Headers:       map[string]string{"Authorization": getAuthToken(t, "users", "regular2@example.com")},
			TestAppFactory: setupTestApp,
			BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
				if err := stubTaskNotifications(app); err != nil {
					t.Fatal(err)
				}
				app.ResetEventCalls()
			},
			ExpectedStatus:  404,
			ExpectedContent: []string{`"data":{}`},
			ExpectedEvents:  map[string]int{"*": 0},
		},
		{
			Name:   "regular user updating their own notification",
			Method: http.MethodPatch,
			URL:    "/api/collections/taskNotifications/records/" + strings.Repeat("a", 15),
			Body:   strings.NewReader(`{"read":true}`),
			Headers:       map[string]string{"Authorization": getAuthToken(t, "users", "regular1@example.com")},
			TestAppFactory: setupTestApp,
			BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
				if err := stubTaskNotifications(app); err != nil {
					t.Fatal(err)
				}
				app.ResetEventCalls()
			},
			ExpectedStatus: 200,
			ExpectedContent: []string{`"id":"` + strings.Repeat("a", 15) + `"`, `"read":true`},
			ExpectedEvents: map[string]int{
				"*": 0, "OnRecordUpdateRequest": 1, "OnModelUpdate": 1, "OnModelValidate": 1,
				"OnModelUpdateExecute": 1, "OnModelAfterUpdateSuccess": 1, "OnRecordUpdate": 1,
				"OnRecordValidate": 1, "OnRecordUpdateExecute": 1, "OnRecordAfterUpdateSuccess": 1,
				"OnRecordEnrich": 1,
			},
		},
		{
			Name:   "maintainer updating another user notification",
			Method: http.MethodPatch,
			URL:    "/api/collections/taskNotifications/records/" + strings.Repeat("c", 15),
			Body:   strings.NewReader(`{"read":true}`),
			Headers:       map[string]string{"Authorization": getAuthToken(t, "users", "test2@example.com")},
			TestAppFactory: setupTestApp,
			BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
				if err := stubTaskNotifications(app); err != nil {
					t.Fatal(err)
				}
				app.ResetEventCalls()
			},
			ExpectedStatus:  404,
			ExpectedContent: []string{`"data":{}`},
			ExpectedEvents:  map[string]int{"*": 0},
		},
		{
			Name:   "maintainer updating their own notification",
			Method: http.MethodPatch,
			URL:    "/api/collections/taskNotifications/records/" + strings.Repeat("c", 15),
			Body:   strings.NewReader(`{"read":true}`),
			Headers:       map[string]string{"Authorization": getAuthToken(t, "users", "test@example.com")},
			TestAppFactory: setupTestApp,
			BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
				if err := stubTaskNotifications(app); err != nil {
					t.Fatal(err)
				}
				app.ResetEventCalls()
			},
			ExpectedStatus: 200,
			ExpectedContent: []string{`"id":"` + strings.Repeat("c", 15) + `"`, `"read":true`},
			ExpectedEvents: map[string]int{
				"*": 0, "OnRecordUpdateRequest": 1, "OnModelUpdate": 1, "OnModelValidate": 1,
				"OnModelUpdateExecute": 1, "OnModelAfterUpdateSuccess": 1, "OnRecordUpdate": 1,
				"OnRecordValidate": 1, "OnRecordUpdateExecute": 1, "OnRecordAfterUpdateSuccess": 1,
				"OnRecordEnrich": 1,
			},
		},
		{
			Name:   "cannot change processed",
			Method: http.MethodPatch,
			URL:    "/api/collections/taskNotifications/records/" + strings.Repeat("c", 15),
			Body:   strings.NewReader(`{"processed":false}`),
			Headers:       map[string]string{"Authorization": getAuthToken(t, "users", "test@example.com")},
			TestAppFactory: setupTestApp,
			BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
				if err := stubTaskNotifications(app); err != nil {
					t.Fatal(err)
				}
				app.ResetEventCalls()
			},
			ExpectedStatus:  404,
			ExpectedContent: []string{`"data":{}`},
			ExpectedEvents:  map[string]int{"*": 0},
		},
		{
			Name:   "cannot change user",
			Method: http.MethodPatch,
			URL:    "/api/collections/taskNotifications/records/" + strings.Repeat("c", 15),
			Body:   strings.NewReader(`{"user":"i9yke304hd7b1z1"}`),
			Headers:       map[string]string{"Authorization": getAuthToken(t, "users", "test@example.com")},
			TestAppFactory: setupTestApp,
			BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
				if err := stubTaskNotifications(app); err != nil {
					t.Fatal(err)
				}
				app.ResetEventCalls()
			},
			ExpectedStatus:  404,
			ExpectedContent: []string{`"data":{}`},
			ExpectedEvents:  map[string]int{"*": 0},
		},
		{
			Name:   "cannot change task",
			Method: http.MethodPatch,
			URL:    "/api/collections/taskNotifications/records/" + strings.Repeat("c", 15),
			Body:   strings.NewReader(`{"task":"y6q9yvghaiax8v1"}`),
			Headers:       map[string]string{"Authorization": getAuthToken(t, "users", "test@example.com")},
			TestAppFactory: setupTestApp,
			BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
				if err := stubTaskNotifications(app); err != nil {
					t.Fatal(err)
				}
				app.ResetEventCalls()
			},
			ExpectedStatus:  404,
			ExpectedContent: []string{`"data":{}`},
			ExpectedEvents:  map[string]int{"*": 0},
		},
		{
			Name:   "cannot change reason",
			Method: http.MethodPatch,
			URL:    "/api/collections/taskNotifications/records/" + strings.Repeat("c", 15),
			Body:   strings.NewReader(`{"reason":"assigned"}`),
			Headers:       map[string]string{"Authorization": getAuthToken(t, "users", "test@example.com")},
			TestAppFactory: setupTestApp,
			BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
				if err := stubTaskNotifications(app); err != nil {
					t.Fatal(err)
				}
				app.ResetEventCalls()
			},
			ExpectedStatus:  404,
			ExpectedContent: []string{`"data":{}`},
			ExpectedEvents:  map[string]int{"*": 0},
		},
	}

	for _, scenario := range scenarios {
		scenario.Test(t)
	}
}

func TestTaskNotificationDelete(t *testing.T) {
	t.Parallel()

	scenarios := []tests.ApiScenario{
		{
			Name:           "guest",
			Method:         http.MethodDelete,
			URL:            "/api/collections/taskNotifications/records/" + strings.Repeat("a", 15),
			TestAppFactory: setupTestApp,
			BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
				if err := stubTaskNotifications(app); err != nil {
					t.Fatal(err)
				}
				app.ResetEventCalls()
			},
			ExpectedStatus:  404,
			ExpectedContent: []string{`"data":{}`},
			ExpectedEvents:  map[string]int{"*": 0},
		},
		{
			Name:           "regular user deleting another user notification",
			Method:         http.MethodDelete,
			URL:            "/api/collections/taskNotifications/records/" + strings.Repeat("a", 15),
			TestAppFactory: setupTestApp,
			Headers:        map[string]string{"Authorization": getAuthToken(t, "users", "regular2@example.com")},
			BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
				if err := stubTaskNotifications(app); err != nil {
					t.Fatal(err)
				}
				app.ResetEventCalls()
			},
			ExpectedStatus:  404,
			ExpectedContent: []string{`"data":{}`},
			ExpectedEvents:  map[string]int{"*": 0},
		},
		{
			Name:           "regular user deleting their own notification",
			Method:         http.MethodDelete,
			URL:            "/api/collections/taskNotifications/records/" + strings.Repeat("a", 15),
			TestAppFactory: setupTestApp,
			Headers:        map[string]string{"Authorization": getAuthToken(t, "users", "regular1@example.com")},
			BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
				if err := stubTaskNotifications(app); err != nil {
					t.Fatal(err)
				}
				app.ResetEventCalls()
			},
			ExpectedStatus: 204,
			ExpectedEvents: map[string]int{
				"*": 0, "OnRecordDeleteRequest": 1, "OnModelDelete": 1, "OnModelDeleteExecute": 1,
				"OnModelAfterDeleteSuccess": 1, "OnRecordDelete": 1, "OnRecordDeleteExecute": 1,
				"OnRecordAfterDeleteSuccess": 1,
			},
		},
		{
			Name:           "maintainer deleting another user notification",
			Method:         http.MethodDelete,
			URL:            "/api/collections/taskNotifications/records/" + strings.Repeat("c", 15),
			TestAppFactory: setupTestApp,
			Headers:        map[string]string{"Authorization": getAuthToken(t, "users", "test2@example.com")},
			BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
				if err := stubTaskNotifications(app); err != nil {
					t.Fatal(err)
				}
				app.ResetEventCalls()
			},
			ExpectedStatus:  404,
			ExpectedContent: []string{`"data":{}`},
			ExpectedEvents:  map[string]int{"*": 0},
		},
		{
			Name:           "maintainer deleting their own notification",
			Method:         http.MethodDelete,
			URL:            "/api/collections/taskNotifications/records/" + strings.Repeat("c", 15),
			TestAppFactory: setupTestApp,
			Headers:        map[string]string{"Authorization": getAuthToken(t, "users", "test@example.com")},
			BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
				if err := stubTaskNotifications(app); err != nil {
					t.Fatal(err)
				}
				app.ResetEventCalls()
			},
			ExpectedStatus: 204,
			ExpectedEvents: map[string]int{
				"*": 0, "OnRecordDeleteRequest": 1, "OnModelDelete": 1, "OnModelDeleteExecute": 1,
				"OnModelAfterDeleteSuccess": 1, "OnRecordDelete": 1, "OnRecordDeleteExecute": 1,
				"OnRecordAfterDeleteSuccess": 1,
			},
		},
	}

	for _, scenario := range scenarios {
		scenario.Test(t)
	}
}

func stubTaskNotifications(app core.App) error {
	// First create the tasks that will be referenced by notifications
	user1, err := app.FindAuthRecordByEmail("users", "regular1@example.com")
	if err != nil {
		return err
	}

	tasksCol, err := app.FindCollectionByNameOrId("tasks")
	if err != nil {
		return err
	}

	// Create tasks with known IDs (using specific IDs to match notification stubs)
	taskIDs := []string{
		"kbsa9ch7hwyx0ck-1",
		"kbsa9ch7hwyx0ck-2",
		"kbsa9ch7hwyx0ck-3",
	}

	for _, taskID := range taskIDs {
		task := core.NewRecord(tasksCol)
		task.Set("id", taskID)
		task.Set("project", "kbsa9ch7hwyx0ck")
		task.Set("author", user1.Id)
		task.Set("type", "task")
		task.Set("status", "todo")
		task.Set("priority", "medium")
		task.Set("title", "Test Task "+taskID)
		if err := app.Save(task); err != nil {
			return err
		}
	}

	// Now create the notification stubs
	stubs := []map[string]any{
		{"id": strings.Repeat("a", 15), "user": "j4fpu9osy4a032w", "task": "kbsa9ch7hwyx0ck-1", "reason": "assigned", "read": false, "processed": false},
		{"id": strings.Repeat("b", 15), "user": "j4fpu9osy4a032w", "task": "kbsa9ch7hwyx0ck-2", "reason": "mentioned", "read": true, "processed": true},
		{"id": strings.Repeat("c", 15), "user": "hfbbr4l156nrcrm", "task": "kbsa9ch7hwyx0ck-3", "reason": "commented", "read": false, "processed": true},
	}

	collection, err := app.FindCachedCollectionByNameOrId("taskNotifications")
	if err != nil {
		return err
	}

	for _, stub := range stubs {
		record := core.NewRecord(collection)
		record.Load(stub)
		err = app.Save(record)
		if err != nil {
			return err
		}
	}

	return nil
}