package hooks

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

type aiRouteConfig struct {
	Strategy string   `json:"strategy"`
	Targets  []string `json:"targets"`
}

type aiRouterEngine struct {
	mu      sync.Mutex
	breaker *AICircuitBreaker
	rrIndex map[string]int
}

var routerEngines sync.Map

func getRouterEngine(app core.App) *aiRouterEngine {
	key := app.DataDir()
	if ex, ok := routerEngines.Load(key); ok {
		return ex.(*aiRouterEngine)
	}
	eng := &aiRouterEngine{breaker: NewAICircuitBreaker(5000, 300000), rrIndex: map[string]int{}}
	actual, _ := routerEngines.LoadOrStore(key, eng)
	return actual.(*aiRouterEngine)
}

// AIRouter registers OpenAI-compatible /healthz, /v1/models, /v1/chat/completions, and /v1/router/status.
func AIRouter(app core.App) {
	getRouterEngine(app)

	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.GET("/healthz", func(e *core.RequestEvent) error {
			return e.JSON(http.StatusOK, map[string]any{"ok": true, "service": "doodlebook"})
		})

		se.Router.GET("/v1/models", func(e *core.RequestEvent) error {
			if !isAIRouterAuthorized(e) {
				return e.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
			}
			providers, routes, _ := loadAIRouterConfig(e.App)
			data := make([]map[string]any, 0)
			for alias := range routes {
				data = append(data, map[string]any{"id": alias, "object": "model", "owned_by": "doodlebook"})
			}
			for _, p := range providers {
				if !p.Enabled {
					continue
				}
				for _, m := range p.Models {
					data = append(data, map[string]any{"id": p.Slug + "/" + m, "object": "model", "owned_by": p.Slug})
				}
			}
			return e.JSON(http.StatusOK, map[string]any{"object": "list", "data": data})
		})

		se.Router.GET("/v1/router/status", func(e *core.RequestEvent) error {
			if !isAIRouterAuthorized(e) {
				return e.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
			}
			return e.JSON(http.StatusOK, BuildAIRouterStatus(e.App))
		})

		se.Router.POST("/v1/chat/completions", func(e *core.RequestEvent) error {
			if !isAIRouterAuthorized(e) {
				return e.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
			}
			var req aiChatRequest
			if err := e.BindBody(&req); err != nil {
				return e.JSON(http.StatusBadRequest, map[string]any{"error": "invalid JSON request"})
			}
			if req.Model == "" || len(req.Messages) == 0 {
				return e.JSON(http.StatusBadRequest, map[string]any{"error": "model and messages[] are required"})
			}
			if req.Stream {
				return handleChatStream(e, req)
			}
			out, status, err := executeChatCompletion(e.App, req)
			if err != nil {
				return e.JSON(status, map[string]any{"error": map[string]any{"message": err.Error()}})
			}
			return e.JSON(http.StatusOK, out)
		})

		registerAIRouterAdminRoutes(se.Router)

		return se.Next()
	})
}

// BuildAIRouterStatus returns redacted provider/account/circuit-breaker status (keys always masked).
func BuildAIRouterStatus(app core.App) map[string]any {
	eng := getRouterEngine(app)
	providers, routes, _ := loadAIRouterConfig(app)
	pOut := make([]map[string]any, 0, len(providers))
	for _, p := range providers {
		accs := make([]map[string]any, 0, len(p.Accounts))
		for _, a := range p.Accounts {
			enabled := a.Enabled == nil || *a.Enabled
			accs = append(accs, map[string]any{
				"id": a.ID, "enabled": enabled, "keyMask": MaskSecret(a.APIKey),
				"circuit": eng.breaker.Snapshot(p.Slug + ":" + a.ID),
			})
		}
		pOut = append(pOut, map[string]any{
			"id": p.Slug, "kind": p.Kind, "enabled": p.Enabled, "models": p.Models, "accounts": accs,
		})
	}
	return map[string]any{"ok": true, "providers": pOut, "routes": routes}
}

// ExecuteAIChat executes one prompt through the Sovereign AI Router (used by workflow node_ai_chat).
func ExecuteAIChat(app core.App, model, prompt, system string) (map[string]any, error) {
	msgs := make([]aiMessage, 0, 2)
	if system != "" {
		msgs = append(msgs, aiMessage{Role: "system", Content: system})
	}
	msgs = append(msgs, aiMessage{Role: "user", Content: prompt})
	out, _, err := executeChatCompletion(app, aiChatRequest{Model: model, Messages: msgs})
	if err != nil {
		return nil, err
	}
	text := ""
	if choices, ok := out["choices"].([]map[string]any); ok && len(choices) > 0 {
		if msg, ok := choices[0]["message"].(map[string]any); ok {
			text, _ = msg["content"].(string)
		}
	}
	return map[string]any{"content": text, "raw": out}, nil
}

func isAIRouterAuthorized(e *core.RequestEvent) bool {
	if HasMinRole(ResolveRequestRole(e, ""), "operator") {
		return true
	}
	_, _, expected := loadAIRouterConfig(e.App)
	if expected == "" {
		return false
	}
	authHeader := e.Request.Header.Get("Authorization")
	if !strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
		return false
	}
	h1 := sha256.Sum256([]byte(strings.TrimSpace(authHeader[7:])))
	h2 := sha256.Sum256([]byte(expected))
	return subtle.ConstantTimeCompare(h1[:], h2[:]) == 1
}

type targetCandidate struct {
	provider aiProviderConfig
	account  aiAccountConfig
	model    string
}

func resolveTargets(app core.App, requestedModel string) []targetCandidate {
	eng := getRouterEngine(app)
	providers, routes, _ := loadAIRouterConfig(app)

	var specs []string
	if rule, ok := routes[requestedModel]; ok && len(rule.Targets) > 0 {
		specs = append(specs, rule.Targets...)
		if rule.Strategy == "round-robin" && len(specs) > 1 {
			eng.mu.Lock()
			idx := eng.rrIndex[requestedModel] % len(specs)
			eng.rrIndex[requestedModel] = idx + 1
			eng.mu.Unlock()
			specs = append(specs[idx:], specs[:idx]...)
		}
	} else if strings.Contains(requestedModel, "/") {
		specs = []string{requestedModel}
	} else {
		for _, p := range providers {
			if !p.Enabled {
				continue
			}
			for _, m := range p.Models {
				if m == requestedModel {
					specs = append(specs, p.Slug+"/"+m)
				}
			}
		}
	}

	out := make([]targetCandidate, 0)
	for _, spec := range specs {
		slug, upModel, ok := strings.Cut(spec, "/")
		if !ok {
			continue
		}
		for _, p := range providers {
			if p.Slug != slug || !p.Enabled {
				continue
			}
			for _, acc := range p.Accounts {
				if acc.Enabled != nil && !*acc.Enabled {
					continue
				}
				if eng.breaker.IsAvailable(p.Slug + ":" + acc.ID) {
					out = append(out, targetCandidate{provider: p, account: acc, model: upModel})
				}
			}
		}
	}
	return out
}

func executeChatCompletion(app core.App, req aiChatRequest) (map[string]any, int, error) {
	candidates := resolveTargets(app, req.Model)
	if len(candidates) == 0 {
		return nil, http.StatusServiceUnavailable, fmt.Errorf("no available upstream target for model %q", req.Model)
	}
	eng := getRouterEngine(app)
	lastStatus := 0
	for _, c := range candidates {
		accKey := c.provider.Slug + ":" + c.account.ID
		httpReq, err := buildUpstreamHTTPRequest(c.provider, c.account, c.model, req, false)
		if err != nil {
			continue
		}
		timeoutMs := c.provider.TimeoutMs
		if timeoutMs <= 0 {
			timeoutMs = 60000
		}
		started := time.Now()
		res, err := (&http.Client{Timeout: time.Duration(timeoutMs) * time.Millisecond}).Do(httpReq)
		if err != nil {
			lastStatus = 0
			eng.breaker.RecordFailure(accKey, 0)
			continue
		}
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
		_ = res.Body.Close()
		if res.StatusCode >= 400 {
			lastStatus = res.StatusCode
			eng.breaker.RecordFailure(accKey, res.StatusCode)
			continue
		}
		out, err := normalizeProviderJSON(c.provider.Kind, raw, req.Model)
		if err != nil {
			eng.breaker.RecordFailure(accKey, 502)
			continue
		}
		eng.breaker.RecordSuccess(accKey, time.Since(started).Milliseconds())
		return out, http.StatusOK, nil
	}
	return nil, http.StatusBadGateway, fmt.Errorf("all upstream targets failed (last HTTP %d)", lastStatus)
}

func handleChatStream(e *core.RequestEvent, req aiChatRequest) error {
	candidates := resolveTargets(e.App, req.Model)
	if len(candidates) == 0 {
		return e.JSON(http.StatusServiceUnavailable, map[string]any{"error": "no available streaming upstream"})
	}
	eng := getRouterEngine(e.App)
	lastStatus := 0
	for _, c := range candidates {
		accKey := c.provider.Slug + ":" + c.account.ID
		httpReq, err := buildUpstreamHTTPRequest(c.provider, c.account, c.model, req, true)
		if err != nil {
			continue
		}
		timeoutMs := c.provider.TimeoutMs
		if timeoutMs <= 0 {
			timeoutMs = 60000
		}
		started := time.Now()
		res, err := (&http.Client{Timeout: time.Duration(timeoutMs) * time.Millisecond}).Do(httpReq.WithContext(e.Request.Context()))
		if err != nil {
			eng.breaker.RecordFailure(accKey, 0)
			continue
		}
		if res.StatusCode >= 400 {
			lastStatus = res.StatusCode
			_ = res.Body.Close()
			eng.breaker.RecordFailure(accKey, res.StatusCode)
			continue
		}
		eng.breaker.RecordSuccess(accKey, time.Since(started).Milliseconds())
		e.Response.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		e.Response.Header().Set("Cache-Control", "no-cache")
		e.Response.WriteHeader(http.StatusOK)
		pipeTranslatedSSE(c.provider.Kind, res.Body, e.Response, req.Model)
		_ = res.Body.Close()
		return nil
	}
	return e.JSON(http.StatusBadGateway, map[string]any{"error": fmt.Sprintf("streaming failed (last HTTP %d)", lastStatus)})
}

func loadAIRouterConfig(app core.App) ([]aiProviderConfig, map[string]aiRouteConfig, string) {
	routerKey := strings.TrimSpace(os.Getenv("DOODLEBOOK_AI_ROUTER_KEY"))
	var providers []aiProviderConfig
	routes := map[string]aiRouteConfig{}

	if recs, err := app.FindAllRecords("aiProviders"); err == nil && len(recs) > 0 {
		for _, r := range recs {
			var models []string
			var accs []aiAccountConfig
			_ = r.UnmarshalJSONField("models", &models)
			_ = r.UnmarshalJSONField("accounts", &accs)
			for i := range accs {
				accs[i].APIKey = DecryptWorkflowSecret(app, accs[i].APIKey)
			}
			providers = append(providers, aiProviderConfig{
				Slug: r.GetString("slug"), Kind: r.GetString("kind"), BaseURL: r.GetString("baseUrl"),
				Models: models, Accounts: accs, Enabled: r.GetBool("enabled"), TimeoutMs: r.GetInt("timeoutMs"),
			})
		}
	}
	if rRecs, err := app.FindAllRecords("aiRoutes"); err == nil {
		for _, r := range rRecs {
			var targets []string
			_ = r.UnmarshalJSONField("targets", &targets)
			routes[r.GetString("alias")] = aiRouteConfig{Strategy: r.GetString("strategy"), Targets: targets}
		}
	}
	if len(providers) > 0 {
		return providers, routes, routerKey
	}

	vaultPath := strings.TrimSpace(os.Getenv("DOODLEBOOK_AI_VAULT_FILE"))
	if vaultPath == "" {
		return providers, routes, routerKey
	}
	raw, err := os.ReadFile(vaultPath)
	if err != nil {
		return providers, routes, routerKey
	}
	var vf struct {
		RouterAPIKey string                   `json:"routerApiKey"`
		Routes       map[string]aiRouteConfig `json:"routes"`
		Providers    []struct {
			ID       string            `json:"id"`
			Kind     string            `json:"kind"`
			BaseURL  string            `json:"baseUrl"`
			Enabled  *bool             `json:"enabled"`
			Models   []string          `json:"models"`
			Accounts []aiAccountConfig `json:"accounts"`
		} `json:"providers"`
	}
	if json.Unmarshal(raw, &vf) != nil {
		return providers, routes, routerKey
	}
	if routerKey == "" {
		routerKey = vf.RouterAPIKey
	}
	if vf.Routes != nil {
		routes = vf.Routes
	}
	for _, p := range vf.Providers {
		providers = append(providers, aiProviderConfig{
			Slug: p.ID, Kind: p.Kind, BaseURL: p.BaseURL, Models: p.Models,
			Accounts: p.Accounts, Enabled: p.Enabled == nil || *p.Enabled,
		})
	}
	return providers, routes, routerKey
}
