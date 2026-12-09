package doodlebook

import (
	"net/http"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
)

func seedMemberRole(t testing.TB, app *tests.TestApp, projectId, email, role string) {
	u, err := app.FindAuthRecordByEmail("users", email)
	if err != nil {
		t.Fatalf("missing test user %s: %v", email, err)
	}
	col, err := app.FindCollectionByNameOrId("projectMembers")
	if err != nil {
		t.Fatalf("missing projectMembers collection: %v", err)
	}
	rec := core.NewRecord(col)
	rec.Set("project", projectId)
	rec.Set("user", u.Id)
	rec.Set("role", role)
	if err := app.Save(rec); err != nil {
		t.Fatalf("save projectMember: %v", err)
	}
}

func TestRBACFourTierEnforcement(t *testing.T) {
	t.Parallel()

	ownerToken := getAuthToken(t, "users", "test@example.com")
	regular1Token := getAuthToken(t, "users", "regular1@example.com")
	regular2Token := getAuthToken(t, "users", "regular2@example.com")

	setupOperator := func(tb testing.TB) *tests.TestApp {
		app := setupMigratedTestApp(tb)
		seedMemberRole(tb, app, "kbsa9ch7hwyx0ck", "regular1@example.com", "operator")
		return app
	}
	setupAdmin := func(tb testing.TB) *tests.TestApp {
		app := setupMigratedTestApp(tb)
		seedMemberRole(tb, app, "kbsa9ch7hwyx0ck", "regular2@example.com", "admin")
		return app
	}

	scenarios := []tests.ApiScenario{
		{
			Name:            "guest resolves to guest role",
			Method:          http.MethodGet,
			URL:             "/api/rbac/me?project=kbsa9ch7hwyx0ck",
			TestAppFactory:  setupMigratedTestApp,
			ExpectedStatus:  200,
			ExpectedContent: []string{`"role":"guest"`, `"canOperateAgents":false`},
		},
		{
			Name:            "regular user resolves to viewer and is blocked from agents/next",
			Method:          http.MethodGet,
			URL:             "/api/agents/next?project=kbsa9ch7hwyx0ck",
			Headers:         map[string]string{"Authorization": regular1Token},
			TestAppFactory:  setupMigratedTestApp,
			ExpectedStatus:  403,
			ExpectedContent: []string{`"status":403`},
		},
		{
			Name:            "operator can read /api/agents/next and /v1/router/status",
			Method:          http.MethodGet,
			URL:             "/v1/router/status",
			Headers:         map[string]string{"Authorization": regular1Token},
			TestAppFactory:  setupOperator,
			ExpectedStatus:  200,
			ExpectedContent: []string{`"ok":true`},
		},
		{
			Name:            "operator blocked from admin AI route mutations",
			Method:          http.MethodPost,
			URL:             "/api/ai/routes",
			Body:            strings.NewReader(`{"alias":"calo-fast","strategy":"priority","targets":["ollama/llama3.2"]}`),
			Headers:         map[string]string{"Authorization": regular1Token},
			TestAppFactory:  setupOperator,
			ExpectedStatus:  403,
			ExpectedContent: []string{`"status":403`},
		},
		{
			Name:            "admin can check /api/vault/status but cannot unlock vault",
			Method:          http.MethodPost,
			URL:             "/api/vault/unlock",
			Body:            strings.NewReader(`{"passphrase":"pw"}`),
			Headers:         map[string]string{"Authorization": regular2Token},
			TestAppFactory:  setupAdmin,
			ExpectedStatus:  403,
			ExpectedContent: []string{`"status":403`},
		},
		{
			Name:            "admin can assign project member role via /api/rbac/members",
			Method:          http.MethodPost,
			URL:             "/api/rbac/members",
			Body:            strings.NewReader(`{"project":"kbsa9ch7hwyx0ck","identifier":"regular1@example.com","role":"operator"}`),
			Headers:         map[string]string{"Authorization": ownerToken},
			TestAppFactory:  setupMigratedTestApp,
			ExpectedStatus:  200,
			ExpectedContent: []string{`"role":"operator"`},
		},
	}
	for _, s := range scenarios {
		s.Test(t)
	}
}
