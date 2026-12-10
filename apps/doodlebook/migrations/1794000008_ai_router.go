package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

const (
	aiProvidersCollectionId = "pbc_dlbk_ai_providers"
	aiRoutesCollectionId    = "pbc_dlbk_ai_routes"
)

func init() {
	m.Register(upAIRouter, downAIRouter)
}

func upAIRouter(app core.App) error {
	providers, err := app.FindCollectionByNameOrId("aiProviders")
	if err != nil {
		providers = core.NewBaseCollection("aiProviders", aiProvidersCollectionId)
	}
	providers.ListRule = stringPtr(maintainerRule)
	providers.ViewRule = stringPtr(maintainerRule)
	providers.CreateRule = stringPtr(maintainerRule)
	providers.UpdateRule = stringPtr(maintainerRule)
	providers.DeleteRule = stringPtr(maintainerRule)

	addFieldIfMissing(&providers.Fields, &core.TextField{Name: "slug", Required: true, Max: 80})
	addFieldIfMissing(&providers.Fields, &core.SelectField{
		Name:      "kind",
		Required:  true,
		Values:    []string{"openai", "anthropic", "gemini", "ollama"},
		MaxSelect: 1,
	})
	addFieldIfMissing(&providers.Fields, &core.TextField{Name: "baseUrl", Required: true, Max: 500})
	addFieldIfMissing(&providers.Fields, &core.JSONField{Name: "models", MaxSize: 100000})
	addFieldIfMissing(&providers.Fields, &core.JSONField{Name: "accounts", MaxSize: 200000})
	addFieldIfMissing(&providers.Fields, &core.BoolField{Name: "enabled"})
	addFieldIfMissing(&providers.Fields, &core.NumberField{Name: "timeoutMs", OnlyInt: true, Min: floatPtr(0)})
	addAutodatesIfMissing(&providers.Fields)
	providers.AddIndex("idx_dlbk_ai_provider_slug", true, "slug", "")
	if err := app.Save(providers); err != nil {
		return err
	}

	routes, err := app.FindCollectionByNameOrId("aiRoutes")
	if err != nil {
		routes = core.NewBaseCollection("aiRoutes", aiRoutesCollectionId)
	}
	routes.ListRule = stringPtr(maintainerRule)
	routes.ViewRule = stringPtr(maintainerRule)
	routes.CreateRule = stringPtr(maintainerRule)
	routes.UpdateRule = stringPtr(maintainerRule)
	routes.DeleteRule = stringPtr(maintainerRule)

	addFieldIfMissing(&routes.Fields, &core.TextField{Name: "alias", Required: true, Max: 100})
	addFieldIfMissing(&routes.Fields, &core.SelectField{
		Name:      "strategy",
		Required:  true,
		Values:    []string{"priority", "round-robin"},
		MaxSelect: 1,
	})
	addFieldIfMissing(&routes.Fields, &core.JSONField{Name: "targets", Required: true, MaxSize: 100000})
	addAutodatesIfMissing(&routes.Fields)
	routes.AddIndex("idx_dlbk_ai_route_alias", true, "alias", "")
	return app.Save(routes)
}

func downAIRouter(app core.App) error {
	for _, name := range []string{"aiRoutes", "aiProviders"} {
		if c, err := app.FindCollectionByNameOrId(name); err == nil {
			if err := app.Delete(c); err != nil {
				return err
			}
		}
	}
	return nil
}
