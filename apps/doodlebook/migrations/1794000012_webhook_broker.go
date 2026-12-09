package migrations

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

const (
	webhookProvidersCollectionId  = "pbc_dlbk_wh_providers"
	webhookConsumersCollectionId  = "pbc_dlbk_wh_consumers"
	webhookDeliveriesCollectionId = "pbc_dlbk_wh_deliveries"
)

func init() {
	m.Register(upWebhookBroker, downWebhookBroker)
}

func upWebhookBroker(app core.App) error {
	providers, err := app.FindCollectionByNameOrId("webhookProviders")
	if err != nil {
		providers = core.NewBaseCollection("webhookProviders", webhookProvidersCollectionId)
	}
	providers.ListRule = stringPtr(maintainerRule)
	providers.ViewRule = stringPtr(maintainerRule)
	providers.CreateRule = stringPtr(maintainerRule)
	providers.UpdateRule = stringPtr(maintainerRule)
	providers.DeleteRule = stringPtr(maintainerRule)

	addFieldIfMissing(&providers.Fields, &core.TextField{Name: "slug", Required: true, Max: 80})
	addFieldIfMissing(&providers.Fields, &core.SelectField{
		Name:      "providerType",
		Required:  true,
		Values:    []string{"midtrans", "mw-pay-outbox", "hmac-sha256"},
		MaxSelect: 1,
	})
	addFieldIfMissing(&providers.Fields, &core.TextField{Name: "secret", Max: 2000})
	addFieldIfMissing(&providers.Fields, &core.BoolField{Name: "active"})
	addAutodatesIfMissing(&providers.Fields)
	providers.AddIndex("idx_dlbk_wh_provider_slug", true, "slug", "")
	if err := app.Save(providers); err != nil {
		return err
	}

	consumers, err := app.FindCollectionByNameOrId("webhookConsumers")
	if err != nil {
		consumers = core.NewBaseCollection("webhookConsumers", webhookConsumersCollectionId)
	}
	consumers.ListRule = stringPtr(maintainerRule)
	consumers.ViewRule = stringPtr(maintainerRule)
	consumers.CreateRule = stringPtr(maintainerRule)
	consumers.UpdateRule = stringPtr(maintainerRule)
	consumers.DeleteRule = stringPtr(maintainerRule)

	addFieldIfMissing(&consumers.Fields, &core.TextField{Name: "name", Required: true, Max: 120})
	addFieldIfMissing(&consumers.Fields, &core.TextField{Name: "url", Required: true, Max: 1000})
	addFieldIfMissing(&consumers.Fields, &core.TextField{Name: "eventPattern", Required: true, Max: 200})
	addFieldIfMissing(&consumers.Fields, &core.TextField{Name: "secret", Max: 2000})
	addFieldIfMissing(&consumers.Fields, &core.BoolField{Name: "active"})
	addAutodatesIfMissing(&consumers.Fields)
	if err := app.Save(consumers); err != nil {
		return err
	}

	deliveries, err := app.FindCollectionByNameOrId("webhookDeliveries")
	if err != nil {
		deliveries = core.NewBaseCollection("webhookDeliveries", webhookDeliveriesCollectionId)
	}
	deliveries.ListRule = stringPtr(maintainerRule)
	deliveries.ViewRule = stringPtr(maintainerRule)
	deliveries.CreateRule = nil
	deliveries.UpdateRule = nil
	deliveries.DeleteRule = stringPtr(maintainerRule)

	addFieldIfMissing(&deliveries.Fields, &core.TextField{Name: "eventId", Required: true, Max: 128})
	addFieldIfMissing(&deliveries.Fields, &core.TextField{Name: "provider", Required: true, Max: 80})
	addFieldIfMissing(&deliveries.Fields, &core.TextField{Name: "eventType", Required: true, Max: 120})
	addFieldIfMissing(&deliveries.Fields, &core.TextField{Name: "consumer", Required: true, Max: 120})
	addFieldIfMissing(&deliveries.Fields, &core.TextField{Name: "targetUrl", Required: true, Max: 1000})
	addFieldIfMissing(&deliveries.Fields, &core.TextField{Name: "payload", Max: 2000000})
	addFieldIfMissing(&deliveries.Fields, &core.SelectField{
		Name:      "status",
		Required:  true,
		Values:    []string{"pending", "delivered", "failed", "dlq"},
		MaxSelect: 1,
	})
	addFieldIfMissing(&deliveries.Fields, &core.NumberField{Name: "attempts", OnlyInt: true, Min: floatPtr(0)})
	addFieldIfMissing(&deliveries.Fields, &core.NumberField{Name: "maxAttempts", OnlyInt: true, Min: floatPtr(1)})
	addFieldIfMissing(&deliveries.Fields, &core.TextField{Name: "nextRetryAt", Max: 64})
	addFieldIfMissing(&deliveries.Fields, &core.NumberField{Name: "lastStatus", OnlyInt: true, Min: floatPtr(0)})
	addFieldIfMissing(&deliveries.Fields, &core.TextField{Name: "lastError", Max: 2000})
	addFieldIfMissing(&deliveries.Fields, &core.TextField{Name: "deliveredAt", Max: 64})
	addAutodatesIfMissing(&deliveries.Fields)
	deliveries.AddIndex("idx_dlbk_wh_delivery_ec", true, "eventId, consumer", "")
	deliveries.AddIndex("idx_dlbk_wh_delivery_status", false, "status, nextRetryAt", "")
	return app.Save(deliveries)
}

func downWebhookBroker(app core.App) error {
	for _, name := range []string{"webhookDeliveries", "webhookConsumers", "webhookProviders"} {
		if c, err := app.FindCollectionByNameOrId(name); err == nil {
			if err := app.Delete(c); err != nil {
				return err
			}
		}
	}
	return nil
}
