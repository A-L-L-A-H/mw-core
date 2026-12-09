package doodlebook

import (
	"net/http"
	"strings"
	"testing"

	"doodlebook/hooks"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
)

func TestAgentLeasesProofGateBrainAndMCP(t *testing.T) {
	t.Parallel()

	app := setupMigratedTestApp(t)
	defer app.Cleanup()

	tasksCol, _ := app.FindCollectionByNameOrId("tasks")
	t1 := core.NewRecord(tasksCol)
	t1.Set("project", "kbsa9ch7hwyx0ck")
	t1.Set("author", "hfbbr4l156nrcrm")
	t1.Set("type", "task")
	t1.Set("status", "todo")
	t1.Set("priority", "high")
	t1.Set("title", "Wave1 Task A")
	t1.Set("wave", "W1")
	t1.Set("ownerGlobs", `["hooks/vault_*.go"]`)
	if err := app.Save(t1); err != nil {
		t.Fatalf("save t1: %v", err)
	}

	t2 := core.NewRecord(tasksCol)
	t2.Set("project", "kbsa9ch7hwyx0ck")
	t2.Set("author", "hfbbr4l156nrcrm")
	t2.Set("type", "task")
	t2.Set("status", "todo")
	t2.Set("priority", "medium")
	t2.Set("title", "Wave1 Task B depends on A")
	t2.Set("wave", "W1")
	t2.Set("dependsOn", `["`+t1.Id+`"]`)
	t2.Set("ownerGlobs", `["hooks/vault_hook.go"]`)
	if err := app.Save(t2); err != nil {
		t.Fatalf("save t2: %v", err)
	}

	ready, err := hooks.ListReadyAgentTasks(app, "kbsa9ch7hwyx0ck")
	if err != nil || len(ready) != 1 || ready[0]["id"] != t1.Id {
		t.Fatalf("expected only t1 ready initially, got %+v (err=%v)", ready, err)
	}

	// Agent A claims t1
	if _, code, msg := hooks.ClaimAgentTask(app, t1.Id, "agent-alpha", nil, 300); code != 200 {
		t.Fatalf("agent-alpha claim failed: %d %s", code, msg)
	}
	// Agent B tries overlapping task t2 -> blocked by dependency and overlapping glob
	if _, code, _ := hooks.ClaimAgentTask(app, t2.Id, "agent-beta", nil, 300); code != 409 {
		t.Fatalf("expected 409 conflict for agent-beta, got %d", code)
	}
	// Proof gate rejects verifyExit != 0
	if _, code, _ := hooks.CompleteAgentTask(app, t1.Id, "agent-alpha", 1, "fail", "abc123"); code != 400 {
		t.Fatalf("expected proof gate 400 on verifyExit=1, got %d", code)
	}
	// Complete t1 cleanly
	doneRec, code, msg := hooks.CompleteAgentTask(app, t1.Id, "agent-alpha", 0, "go test ok", "abc123")
	if code != 200 || doneRec.GetString("proofHash") == "" {
		t.Fatalf("complete failed: %d %s", code, msg)
	}

	// Now t2 is ready
	readyAfter, _ := hooks.ListReadyAgentTasks(app, "kbsa9ch7hwyx0ck")
	if len(readyAfter) != 1 || readyAfter[0]["id"] != t2.Id {
		t.Fatalf("expected t2 ready after t1 done, got %+v", readyAfter)
	}

	// Brain recall finds proof episode
	recalled, err := hooks.RecallAgentBrain(app, "proof", 5)
	if err != nil || len(recalled["episodes"].([]map[string]any)) == 0 {
		t.Fatalf("expected brain recall to find proof episode, got %+v err=%v", recalled, err)
	}

	// MCP HTTP test
	token := getAuthToken(t, "users", "test@example.com")
	(&tests.ApiScenario{
		Name:   "MCP tools/list exposes sovereign tools",
		Method: http.MethodPost,
		URL:    "/mcp",
		Body:   strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`),
		Headers: map[string]string{
			"Authorization": token,
		},
		TestAppFactory:  setupMigratedTestApp,
		ExpectedStatus:  200,
		ExpectedContent: []string{`"tasks_claim"`, `"tasks_complete"`, `"ai_router_status"`},
	}).Test(t)
}
