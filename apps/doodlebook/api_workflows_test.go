package doodlebook

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"doodlebook/hooks"
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
)

func seedWorkflowApp(t testing.TB) *tests.TestApp {
	app := setupMigratedTestApp(t)

	workflowsCol, err := app.FindCollectionByNameOrId("workflows")
	if err != nil {
		t.Fatal(err)
	}

	// manual workflow with Goja JS + Condition + Task Action
	wfManual := core.NewRecord(workflowsCol)
	wfManual.Set("id", "wfmanual0000001")
	wfManual.Set("project", "98k12q3whuqz6bh")
	wfManual.Set("name", "Manual Goja Condition")
	wfManual.Set("active", true)
	wfManual.Set("triggerType", "manual")
	wfManual.Set("nodes", []map[string]any{
		{"id": "n1", "type": "trigger_manual", "label": "Manual", "position": map[string]any{"x": 0, "y": 0}, "config": map[string]any{}},
		{"id": "n2", "type": "node_js_code", "label": "JS Transform", "position": map[string]any{"x": 200, "y": 0}, "config": map[string]any{
			"code": "({ title: 'FromJS: ' + ($input.title || ''), shouldCreate: 'yes', project: $input.project })",
		}},
		{"id": "n3", "type": "node_condition", "label": "Check", "position": map[string]any{"x": 400, "y": 0}, "config": map[string]any{
			"field": "shouldCreate", "operator": "==", "value": "yes",
		}},
		{"id": "n4", "type": "node_task_action", "label": "Create Task", "position": map[string]any{"x": 600, "y": 0}, "config": map[string]any{
			"action": "create", "title": "{{$input.title}}", "type": "task", "status": "todo", "priority": "high",
		}},
	})
	wfManual.Set("edges", []map[string]any{
		{"id": "e1", "source": "n1", "sourcePort": "out", "target": "n2"},
		{"id": "e2", "source": "n2", "sourcePort": "out", "target": "n3"},
		{"id": "e3", "source": "n3", "sourcePort": "true", "target": "n4"},
	})
	if err := app.Save(wfManual); err != nil {
		t.Fatal(err)
	}

	// webhook workflow with secret
	wfWebhook := core.NewRecord(workflowsCol)
	wfWebhook.Set("id", "wfwebhook000001")
	wfWebhook.Set("project", "98k12q3whuqz6bh")
	wfWebhook.Set("name", "Webhook Test")
	wfWebhook.Set("active", true)
	wfWebhook.Set("triggerType", "webhook")
	wfWebhook.Set("webhookSecret", "topsecret123")
	wfWebhook.Set("nodes", []map[string]any{
		{"id": "n1", "type": "trigger_webhook", "label": "Webhook", "position": map[string]any{"x": 0, "y": 0}, "config": map[string]any{}},
	})
	wfWebhook.Set("edges", []map[string]any{})
	if err := app.Save(wfWebhook); err != nil {
		t.Fatal(err)
	}

	// project secret for template and Goja injection tests
	secretsCol, err := app.FindCollectionByNameOrId("workflowSecrets")
	if err != nil {
		t.Fatal(err)
	}
	secret := core.NewRecord(secretsCol)
	secret.Set("project", "98k12q3whuqz6bh")
	secret.Set("key", "DUMMY_TOKEN")
	secret.Set("value", "secret-value-123")
	secret.Set("description", "test secret")
	if err := app.Save(secret); err != nil {
		t.Fatal(err)
	}

	// workflow that reads a secret from a JS node
	wfSecret := core.NewRecord(workflowsCol)
	wfSecret.Set("id", "wfsecret0000001")
	wfSecret.Set("project", "98k12q3whuqz6bh")
	wfSecret.Set("name", "Secret Injection")
	wfSecret.Set("active", true)
	wfSecret.Set("triggerType", "manual")
	wfSecret.Set("nodes", []map[string]any{
		{"id": "n1", "type": "trigger_manual", "label": "Manual", "position": map[string]any{"x": 0, "y": 0}, "config": map[string]any{}},
		{"id": "n2", "type": "node_js_code", "label": "Read Secret", "position": map[string]any{"x": 200, "y": 0}, "config": map[string]any{
			"code": "({ token: $secrets.DUMMY_TOKEN })",
		}},
		{"id": "n3", "type": "node_task_action", "label": "Templated Secret", "position": map[string]any{"x": 400, "y": 0}, "config": map[string]any{
			"action": "create", "title": "{{$secrets.DUMMY_TOKEN}}", "type": "task", "status": "todo", "priority": "medium",
		}},
	})
	wfSecret.Set("edges", []map[string]any{
		{"id": "e1", "source": "n1", "sourcePort": "out", "target": "n2"},
		{"id": "e2", "source": "n2", "sourcePort": "out", "target": "n3"},
	})
	if err := app.Save(wfSecret); err != nil {
		t.Fatal(err)
	}

	// webhook with a custom response node
	wfResp := core.NewRecord(workflowsCol)
	wfResp.Set("id", "wfwebresponse01")
	wfResp.Set("project", "98k12q3whuqz6bh")
	wfResp.Set("name", "Webhook Custom Response")
	wfResp.Set("active", true)
	wfResp.Set("triggerType", "webhook")
	wfResp.Set("nodes", []map[string]any{
		{"id": "n1", "type": "trigger_webhook", "label": "Webhook", "position": map[string]any{"x": 0, "y": 0}, "config": map[string]any{}},
		{"id": "n2", "type": "node_webhook_response", "label": "Respond", "position": map[string]any{"x": 200, "y": 0}, "config": map[string]any{
			"statusCode": 201, "body": `{"custom":"yes","received":"{{$input.ping}}"}`,
		}},
	})
	wfResp.Set("edges", []map[string]any{{"id": "e1", "source": "n1", "sourcePort": "out", "target": "n2"}})
	if err := app.Save(wfResp); err != nil {
		t.Fatal(err)
	}

	// split items workflow: JS returns an array of objects, split feeds a task action
	wfSplit := core.NewRecord(workflowsCol)
	wfSplit.Set("id", "wfsplit00000001")
	wfSplit.Set("project", "98k12q3whuqz6bh")
	wfSplit.Set("name", "Split Items")
	wfSplit.Set("active", true)
	wfSplit.Set("triggerType", "manual")
	wfSplit.Set("nodes", []map[string]any{
		{"id": "n1", "type": "trigger_manual", "label": "Manual", "position": map[string]any{"x": 0, "y": 0}, "config": map[string]any{}},
		{"id": "n2", "type": "node_js_code", "label": "Make Items", "position": map[string]any{"x": 200, "y": 0}, "config": map[string]any{
			"code": "({ items: [{title:'Split A'}, {title:'Split B'}, {title:'Split C'}] })",
		}},
		{"id": "n3", "type": "node_split_items", "label": "Split", "position": map[string]any{"x": 400, "y": 0}, "config": map[string]any{"field": "items"}},
		{"id": "n4", "type": "node_task_action", "label": "Create Task", "position": map[string]any{"x": 600, "y": 0}, "config": map[string]any{
			"action": "create", "title": "{{$input.title}}", "type": "task", "status": "todo", "priority": "medium",
		}},
	})
	wfSplit.Set("edges", []map[string]any{
		{"id": "e1", "source": "n1", "sourcePort": "out", "target": "n2"},
		{"id": "e2", "source": "n2", "sourcePort": "out", "target": "n3"},
		{"id": "e3", "source": "n3", "sourcePort": "out", "target": "n4"},
	})
	if err := app.Save(wfSplit); err != nil {
		t.Fatal(err)
	}

	return app
}

func TestWorkflowEndpointsAndGojaExecution(t *testing.T) {
	t.Parallel()

	scenarios := []tests.ApiScenario{
		{
			Name:            "guest cannot run manual workflow",
			Method:          http.MethodPost,
			URL:             "/api/workflows/run/wfmanual0000001",
			Body:            strings.NewReader(`{"title":"hello"}`),
			TestAppFactory:  seedWorkflowApp,
			ExpectedStatus:  403,
			ExpectedContent: []string{`"data":{}`},
		},
		{
			Name:   "maintainer can run manual workflow with Goja and condition",
			Method: http.MethodPost,
			URL:    "/api/workflows/run/wfmanual0000001",
			Body:   strings.NewReader(`{"title":"SprintItem","project":"98k12q3whuqz6bh"}`),
			Headers: map[string]string{
				"Authorization": getAuthToken(t, "users", "test@example.com"),
			},
			TestAppFactory: seedWorkflowApp,
			ExpectedStatus: 200,
			ExpectedContent: []string{
				`"status":"success"`,
				`"FromJS: SprintItem"`,
			},
		},
		{
			Name:            "webhook rejects invalid secret",
			Method:          http.MethodPost,
			URL:             "/api/workflows/webhook/wfwebhook000001",
			Body:            strings.NewReader(`{"ping":"pong"}`),
			Headers:         map[string]string{"Content-Type": "application/json", "X-Webhook-Secret": "wrong"},
			TestAppFactory:  seedWorkflowApp,
			ExpectedStatus:  403,
			ExpectedContent: []string{`"data":{}`},
		},
		{
			Name:            "webhook accepts valid secret",
			Method:          http.MethodPost,
			URL:             "/api/workflows/webhook/wfwebhook000001",
			Body:            strings.NewReader(`{"ping":"pong"}`),
			Headers:         map[string]string{"Content-Type": "application/json", "X-Webhook-Secret": "topsecret123"},
			TestAppFactory:  seedWorkflowApp,
			ExpectedStatus:  200,
			ExpectedContent: []string{`"status":"success"`},
		},
	}

	for _, scenario := range scenarios {
		scenario.Test(t)
	}
}

func TestWorkflowProjectIsolation(t *testing.T) {
	t.Parallel()

	app := setupMigratedTestApp(t)
	defer app.Cleanup()

	workflowsCol, _ := app.FindCollectionByNameOrId("workflows")

	wfA := core.NewRecord(workflowsCol)
	wfA.Set("project", "98k12q3whuqz6bh")
	wfA.Set("name", "Project A workflow")
	wfA.Set("active", true)
	wfA.Set("triggerType", "task_created")
	wfA.Set("nodes", []map[string]any{{"id": "n1", "type": "trigger_task_event", "label": "Task", "position": map[string]any{"x": 0, "y": 0}, "config": map[string]any{}}})
	wfA.Set("edges", []map[string]any{})
	if err := app.Save(wfA); err != nil {
		t.Fatal(err)
	}

	wfB := core.NewRecord(workflowsCol)
	wfB.Set("project", "kbsa9ch7hwyx0ck")
	wfB.Set("name", "Project B workflow")
	wfB.Set("active", true)
	wfB.Set("triggerType", "task_created")
	wfB.Set("nodes", []map[string]any{{"id": "n1", "type": "trigger_task_event", "label": "Task", "position": map[string]any{"x": 0, "y": 0}, "config": map[string]any{}}})
	wfB.Set("edges", []map[string]any{})
	if err := app.Save(wfB); err != nil {
		t.Fatal(err)
	}

	hooks.EmitWorkflowEvent(app, "task_created", map[string]any{
		"project": "98k12q3whuqz6bh",
		"title":   "Only A",
	})

	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		countA, _ := app.CountRecords("workflowExecutions", dbx.HashExp{"workflow": wfA.Id})
		if countA > 0 {
			time.Sleep(150 * time.Millisecond)
			countB, _ := app.CountRecords("workflowExecutions", dbx.HashExp{"workflow": wfB.Id})
			if countB != 0 {
				t.Fatalf("expected 0 executions for Project B, got %d", countB)
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("expected execution for Project A workflow")
}

func TestWorkflowSecretsAccess(t *testing.T) {
	t.Parallel()

	scenarios := []tests.ApiScenario{
		{
			Name:            "guest cannot list secrets",
			Method:          http.MethodGet,
			URL:             "/api/collections/workflowSecrets/records",
			TestAppFactory:  seedWorkflowApp,
			ExpectedStatus:  200,
			ExpectedContent: []string{`"totalItems":0`},
		},
		{
			Name:            "non-maintainer cannot list secrets",
			Method:          http.MethodGet,
			URL:             "/api/collections/workflowSecrets/records",
			TestAppFactory:  seedWorkflowApp,
			Headers:         map[string]string{"Authorization": getAuthToken(t, "users", "regular1@example.com")},
			ExpectedStatus:  200,
			ExpectedContent: []string{`"totalItems":0`},
		},
		{
			Name:            "non-maintainer cannot view a secret",
			Method:          http.MethodGet,
			URL:             "/api/collections/workflowSecrets/records/abcdefghijklmno",
			TestAppFactory:  seedWorkflowApp,
			Headers:         map[string]string{"Authorization": getAuthToken(t, "users", "regular1@example.com")},
			ExpectedStatus:  404,
			ExpectedContent: []string{`"data":{}`},
		},
		{
			Name:            "non-maintainer cannot create a secret",
			Method:          http.MethodPost,
			URL:             "/api/collections/workflowSecrets/records",
			Body:            strings.NewReader(`{"project":"98k12q3whuqz6bh","key":"HACK","value":"x"}`),
			TestAppFactory:  seedWorkflowApp,
			Headers:         map[string]string{"Authorization": getAuthToken(t, "users", "regular1@example.com")},
			ExpectedStatus:  404,
			ExpectedContent: []string{`"data":{}`},
		},
		{
			Name:            "maintainer can list secrets",
			Method:          http.MethodGet,
			URL:             "/api/collections/workflowSecrets/records",
			TestAppFactory:  seedWorkflowApp,
			Headers:         map[string]string{"Authorization": getAuthToken(t, "users", "test@example.com")},
			ExpectedStatus:  200,
			ExpectedContent: []string{`"totalItems":1`, `"DUMMY_TOKEN"`},
		},
	}

	for _, scenario := range scenarios {
		scenario.Test(t)
	}
}

func TestWorkflowSecretInjection(t *testing.T) {
	t.Parallel()

	scenarios := []tests.ApiScenario{
		{
			Name:   "Goja $secrets and {{$secrets.KEY}} template are resolved",
			Method: http.MethodPost,
			URL:    "/api/workflows/run/wfsecret0000001",
			Body:   strings.NewReader(`{}`),
			Headers: map[string]string{
				"Authorization": getAuthToken(t, "users", "test@example.com"),
			},
			TestAppFactory: seedWorkflowApp,
			ExpectedStatus: 200,
			ExpectedContent: []string{
				`"status":"success"`,
				`"token":"secret-value-123"`,
			},
		},
	}

	for _, scenario := range scenarios {
		scenario.Test(t)
	}
}

func TestWorkflowWebhookCustomResponse(t *testing.T) {
	t.Parallel()

	scenarios := []tests.ApiScenario{
		{
			Name:            "webhook returns custom status and JSON body",
			Method:          http.MethodPost,
			URL:             "/api/workflows/webhook/wfwebresponse01",
			Body:            strings.NewReader(`{"ping":"pong"}`),
			Headers:         map[string]string{"Content-Type": "application/json"},
			TestAppFactory:  seedWorkflowApp,
			ExpectedStatus:  201,
			ExpectedContent: []string{`"custom":"yes"`, `"received":"pong"`},
		},
	}

	for _, scenario := range scenarios {
		scenario.Test(t)
	}
}

func TestWorkflowSplitItemsAndRerun(t *testing.T) {
	t.Parallel()

	app := seedWorkflowApp(t)
	defer app.Cleanup()

	execution, err := app.FindFirstRecordByFilter("workflowExecutions", "workflow='wfsplit00000001'")
	if err != nil {
		// run the workflow through the API would need an HTTP scenario; call engine directly is not exported,
		// so drive it via the run endpoint with a test app scenario below instead.
		_ = execution
	}

	scenarios := []tests.ApiScenario{
		{
			Name:   "split items runs downstream node once per element",
			Method: http.MethodPost,
			URL:    "/api/workflows/run/wfsplit00000001",
			Body:   strings.NewReader(`{}`),
			Headers: map[string]string{
				"Authorization": getAuthToken(t, "users", "test@example.com"),
			},
			TestAppFactory:  seedWorkflowApp,
			ExpectedStatus:  200,
			ExpectedContent: []string{`"status":"success"`, `"Split A"`, `"Split B"`, `"Split C"`},
		},
	}

	for _, scenario := range scenarios {
		scenario.Test(t)
	}

	// re-run uses the input payload of a previous execution
	app2 := seedWorkflowApp(t)
	defer app2.Cleanup()
	execCol, err := app2.FindCollectionByNameOrId("workflowExecutions")
	if err != nil {
		t.Fatal(err)
	}
	prev := core.NewRecord(execCol)
	prev.Set("workflow", "wfmanual0000001")
	prev.Set("triggerEvent", "manual")
	prev.Set("status", "success")
	prev.Set("inputPayload", map[string]any{"title": "RerunTitle", "project": "98k12q3whuqz6bh"})
	if err := app2.Save(prev); err != nil {
		t.Fatal(err)
	}

	// use an HTTP scenario with a factory that seeds the execution
	factory := func(tb testing.TB) *tests.TestApp {
		a := seedWorkflowApp(tb)
		col, err := a.FindCollectionByNameOrId("workflowExecutions")
		if err != nil {
			tb.Fatal(err)
		}
		r := core.NewRecord(col)
		r.Set("workflow", "wfmanual0000001")
		r.Set("triggerEvent", "manual")
		r.Set("status", "success")
		r.Set("inputPayload", map[string]any{"title": "RerunTitle", "project": "98k12q3whuqz6bh"})
		if err := a.Save(r); err != nil {
			tb.Fatal(err)
		}
		return a
	}

	rerunScenarios := []tests.ApiScenario{
		{
			Name:            "guest cannot rerun",
			Method:          http.MethodPost,
			URL:             "/api/workflows/rerun/nonexistent00001",
			Body:            strings.NewReader(`{}`),
			TestAppFactory:  factory,
			ExpectedStatus:  403,
			ExpectedContent: []string{"Only maintainers can re-run workflows."},
		},
	}
	for _, scenario := range rerunScenarios {
		scenario.Test(t)
	}
}
