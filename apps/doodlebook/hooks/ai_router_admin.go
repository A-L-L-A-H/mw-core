package hooks

import (
	"encoding/json"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

func registerAIRouterAdminRoutes(r *router.Router[*core.RequestEvent]) {
	g := r.Group("/api/ai")

	g.POST("/providers", func(e *core.RequestEvent) error {
		if !HasMinRole(ResolveRequestRole(e, ""), "admin") {
			return e.ForbiddenError("Admin role required to configure AI providers.", nil)
		}
		var body struct {
			Slug      string   `json:"slug"`
			Kind      string   `json:"kind"`
			BaseURL   string   `json:"baseUrl"`
			Models    []string `json:"models"`
			AccountID string   `json:"accountId"`
			APIKey    string   `json:"apiKey"`
			Enabled   *bool    `json:"enabled"`
		}
		if err := e.BindBody(&body); err != nil || strings.TrimSpace(body.Slug) == "" || strings.TrimSpace(body.BaseURL) == "" {
			return e.BadRequestError("slug, kind, and baseUrl are required", err)
		}
		col, err := e.App.FindCollectionByNameOrId("aiProviders")
		if err != nil {
			return err
		}
		rec, err := e.App.FindFirstRecordByData("aiProviders", "slug", body.Slug)
		if err != nil {
			rec = core.NewRecord(col)
			rec.Set("slug", body.Slug)
		}
		rec.Set("kind", defaultString(body.Kind, "openai"))
		rec.Set("baseUrl", strings.TrimRight(body.BaseURL, "/"))
		rec.Set("enabled", body.Enabled == nil || *body.Enabled)
		if len(body.Models) > 0 {
			mRaw, _ := json.Marshal(body.Models)
			rec.Set("models", string(mRaw))
		}
		var accs []aiAccountConfig
		_ = rec.UnmarshalJSONField("accounts", &accs)
		if body.APIKey != "" || len(accs) == 0 {
			storedKey := body.APIKey
			if storedKey != "" {
				if unlocked, _ := GetVaultSession(e.App).Status(); unlocked {
					if enc, err := GetVaultSession(e.App).Encrypt(storedKey); err == nil {
						storedKey = enc
					}
				}
			}
			accID := defaultString(body.AccountID, "primary")
			accEnabled := true
			updated := false
			for i := range accs {
				if accs[i].ID == accID {
					if storedKey != "" {
						accs[i].APIKey = storedKey
					}
					accs[i].Enabled = &accEnabled
					updated = true
				}
			}
			if !updated {
				accs = append(accs, aiAccountConfig{ID: accID, APIKey: storedKey, Enabled: &accEnabled})
			}
		}
		aRaw, _ := json.Marshal(accs)
		rec.Set("accounts", string(aRaw))
		if err := e.App.Save(rec); err != nil {
			return e.BadRequestError("Failed to save provider", err)
		}
		return e.JSON(http.StatusOK, BuildAIRouterStatus(e.App))
	})

	g.DELETE("/providers/{slug}", func(e *core.RequestEvent) error {
		if !HasMinRole(ResolveRequestRole(e, ""), "admin") {
			return e.ForbiddenError("Admin role required.", nil)
		}
		rec, err := e.App.FindFirstRecordByData("aiProviders", "slug", e.Request.PathValue("slug"))
		if err != nil {
			return e.NotFoundError("Provider not found", err)
		}
		if err := e.App.Delete(rec); err != nil {
			return err
		}
		return e.JSON(http.StatusOK, BuildAIRouterStatus(e.App))
	})

	g.POST("/routes", func(e *core.RequestEvent) error {
		if !HasMinRole(ResolveRequestRole(e, ""), "admin") {
			return e.ForbiddenError("Admin role required to configure AI routes.", nil)
		}
		var body struct {
			Alias    string   `json:"alias"`
			Strategy string   `json:"strategy"`
			Targets  []string `json:"targets"`
		}
		if err := e.BindBody(&body); err != nil || strings.TrimSpace(body.Alias) == "" || len(body.Targets) == 0 {
			return e.BadRequestError("alias and targets[] are required", err)
		}
		col, err := e.App.FindCollectionByNameOrId("aiRoutes")
		if err != nil {
			return err
		}
		rec, err := e.App.FindFirstRecordByData("aiRoutes", "alias", body.Alias)
		if err != nil {
			rec = core.NewRecord(col)
			rec.Set("alias", body.Alias)
		}
		rec.Set("strategy", defaultString(body.Strategy, "priority"))
		tRaw, _ := json.Marshal(body.Targets)
		rec.Set("targets", string(tRaw))
		if err := e.App.Save(rec); err != nil {
			return e.BadRequestError("Failed to save AI route", err)
		}
		return e.JSON(http.StatusOK, BuildAIRouterStatus(e.App))
	})

	g.DELETE("/routes/{alias}", func(e *core.RequestEvent) error {
		if !HasMinRole(ResolveRequestRole(e, ""), "admin") {
			return e.ForbiddenError("Admin role required.", nil)
		}
		rec, err := e.App.FindFirstRecordByData("aiRoutes", "alias", e.Request.PathValue("alias"))
		if err != nil {
			return e.NotFoundError("Route not found", err)
		}
		if err := e.App.Delete(rec); err != nil {
			return err
		}
		return e.JSON(http.StatusOK, BuildAIRouterStatus(e.App))
	})
}
