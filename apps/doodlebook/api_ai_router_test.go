package doodlebook

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"doodlebook/hooks"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
)

func TestAIRouterFailoverAnthropicAndGeminiTranslation(t *testing.T) {
	t.Parallel()

	var openaiHits atomic.Int32
	openaiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := openaiHits.Add(1)
		if r.Header.Get("Authorization") == "Bearer key-1" {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"rate limit"}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":      "up-1",
			"choices": []map[string]any{{"index": 0, "message": map[string]any{"role": "assistant", "content": "ok-failover"}, "finish_reason": "stop"}},
			"usage":   map[string]any{"prompt_tokens": 4, "completion_tokens": 2, "total_tokens": 6},
		})
		_ = n
	}))
	defer openaiSrv.Close()

	anthropicSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "ant-key-9999" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req["stream"] == true {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"Halo \"}}\n\n")
			_, _ = io.WriteString(w, "data: {\"type\":\"message_stop\"}\n\n")
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"content": []map[string]any{{"type": "text", "text": "anthropic-ok"}},
			"usage":   map[string]any{"input_tokens": 3, "output_tokens": 2},
		})
	}))
	defer anthropicSrv.Close()

	geminiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-goog-api-key") != "gem-key-8888" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"candidates":    []map[string]any{{"content": map[string]any{"parts": []map[string]any{{"text": "gemini-ok"}}}}},
			"usageMetadata": map[string]any{"promptTokenCount": 5, "candidatesTokenCount": 3, "totalTokenCount": 8},
		})
	}))
	defer geminiSrv.Close()

	seedRouter := func(app *tests.TestApp) {
		provCol, _ := app.FindCollectionByNameOrId("aiProviders")
		seedProv := func(slug, kind, base string, models, accs string) {
			rec := core.NewRecord(provCol)
			rec.Set("slug", slug)
			rec.Set("kind", kind)
			rec.Set("baseUrl", base)
			rec.Set("models", models)
			rec.Set("accounts", accs)
			rec.Set("enabled", true)
			if err := app.Save(rec); err != nil {
				t.Fatalf("seed provider %s: %v", slug, err)
			}
		}
		seedProv("openai", "openai", openaiSrv.URL, `["gpt-4o-mini"]`, `[{"id":"k1","apiKey":"key-1"},{"id":"k2","apiKey":"key-2"}]`)
		seedProv("anthropic", "anthropic", anthropicSrv.URL, `["claude-sonnet-4"]`, `[{"id":"main","apiKey":"ant-key-9999"}]`)
		seedProv("gemini", "gemini", geminiSrv.URL, `["gemini-2.5-flash"]`, `[{"id":"main","apiKey":"gem-key-8888"}]`)

		routeCol, _ := app.FindCollectionByNameOrId("aiRoutes")
		for alias, target := range map[string]string{
			"calo-fast":  `["openai/gpt-4o-mini"]`,
			"calo-smart": `["anthropic/claude-sonnet-4"]`,
			"calo-gem":   `["gemini/gemini-2.5-flash"]`,
		} {
			rRec := core.NewRecord(routeCol)
			rRec.Set("alias", alias)
			rRec.Set("strategy", "priority")
			rRec.Set("targets", target)
			_ = app.Save(rRec)
		}
	}

	token := getAuthToken(t, "users", "test@example.com")
	setupWithRouter := func(tb testing.TB) *tests.TestApp {
		app := setupMigratedTestApp(tb)
		seedRouter(app)
		return app
	}

	scenarios := []tests.ApiScenario{
		{
			Name:            "healthz returns ok",
			Method:          http.MethodGet,
			URL:             "/healthz",
			TestAppFactory:  setupMigratedTestApp,
			ExpectedStatus:  200,
			ExpectedContent: []string{`"ok":true`, `"service":"doodlebook"`},
		},
		{
			Name:            "openai 429 fails over to key-2",
			Method:          http.MethodPost,
			URL:             "/v1/chat/completions",
			Body:            strings.NewReader(`{"model":"calo-fast","messages":[{"role":"user","content":"hi"}]}`),
			Headers:         map[string]string{"Authorization": token},
			TestAppFactory:  setupWithRouter,
			ExpectedStatus:  200,
			ExpectedContent: []string{`"content":"ok-failover"`},
		},
		{
			Name:            "anthropic translates SSE to OpenAI stream",
			Method:          http.MethodPost,
			URL:             "/v1/chat/completions",
			Body:            strings.NewReader(`{"model":"calo-smart","stream":true,"messages":[{"role":"user","content":"hi"}]}`),
			Headers:         map[string]string{"Authorization": token},
			TestAppFactory:  setupWithRouter,
			ExpectedStatus:  200,
			ExpectedContent: []string{`"content":"Halo "`, `data: [DONE]`},
		},
		{
			Name:            "gemini JSON response and masked status",
			Method:          http.MethodPost,
			URL:             "/v1/chat/completions",
			Body:            strings.NewReader(`{"model":"calo-gem","messages":[{"role":"user","content":"hi"}]}`),
			Headers:         map[string]string{"Authorization": token},
			TestAppFactory:  setupWithRouter,
			ExpectedStatus:  200,
			ExpectedContent: []string{`"content":"gemini-ok"`},
			AfterTestFunc: func(t testing.TB, app *tests.TestApp, _ *http.Response) {
				st, _ := json.Marshal(hooks.BuildAIRouterStatus(app))
				if strings.Contains(string(st), "ant-key-9999") || strings.Contains(string(st), "gem-key-8888") {
					t.Fatalf("raw API key leaked in router status: %s", string(st))
				}
			},
		},
	}
	for _, s := range scenarios {
		s.Test(t)
	}
}
