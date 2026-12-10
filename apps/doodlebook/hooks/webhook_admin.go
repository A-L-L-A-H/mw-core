package hooks

import (
	"net/http"
	"net/url"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func handleListWebhookProviders(e *core.RequestEvent) error {
	if !HasMinRole(ResolveRequestRole(e, ""), "admin") {
		return e.ForbiddenError("Admin role required.", nil)
	}
	recs, err := e.App.FindRecordsByFilter("webhookProviders", "", "slug", 200, 0, dbx.Params{})
	if err != nil {
		return e.InternalServerError("Failed to list webhook providers", err)
	}
	out := make([]map[string]any, 0, len(recs))
	for _, r := range recs {
		plain := DecryptWorkflowSecret(e.App, r.GetString("secret"))
		out = append(out, map[string]any{
			"id":           r.Id,
			"slug":         r.GetString("slug"),
			"providerType": r.GetString("providerType"),
			"active":       r.GetBool("active"),
			"hasSecret":    plain != "",
			"secretMask":   MaskSecret(plain),
			"created":      r.GetString("created"),
		})
	}
	return e.JSON(http.StatusOK, map[string]any{"providers": out})
}

func handleUpsertWebhookProvider(e *core.RequestEvent) error {
	if !HasMinRole(ResolveRequestRole(e, ""), "admin") {
		return e.ForbiddenError("Admin role required.", nil)
	}
	var body struct {
		Slug         string `json:"slug"`
		ProviderType string `json:"providerType"`
		Secret       string `json:"secret"`
		Active       *bool  `json:"active"`
	}
	if err := e.BindBody(&body); err != nil || strings.TrimSpace(body.Slug) == "" {
		return e.BadRequestError("slug and providerType are required", err)
	}
	switch body.ProviderType {
	case "midtrans", "mw-pay-outbox", "hmac-sha256":
	default:
		return e.BadRequestError("providerType must be midtrans, mw-pay-outbox, or hmac-sha256", nil)
	}
	col, err := e.App.FindCollectionByNameOrId("webhookProviders")
	if err != nil {
		return err
	}
	rec, err := e.App.FindFirstRecordByData("webhookProviders", "slug", strings.TrimSpace(body.Slug))
	if err != nil {
		rec = core.NewRecord(col)
		rec.Set("slug", strings.TrimSpace(body.Slug))
	}
	rec.Set("providerType", body.ProviderType)
	if body.Secret != "" {
		rec.Set("secret", EncryptSecretValue(e.App, body.Secret))
	}
	rec.Set("active", body.Active == nil || *body.Active)
	if err := e.App.Save(rec); err != nil {
		return e.BadRequestError("Failed to save webhook provider", err)
	}
	return e.JSON(http.StatusOK, map[string]any{
		"id": rec.Id, "slug": rec.GetString("slug"), "providerType": rec.GetString("providerType"), "active": rec.GetBool("active"),
	})
}

func handleDeleteWebhookProvider(e *core.RequestEvent) error {
	if !HasMinRole(ResolveRequestRole(e, ""), "admin") {
		return e.ForbiddenError("Admin role required.", nil)
	}
	key := e.Request.PathValue("id")
	rec, err := e.App.FindRecordById("webhookProviders", key)
	if err != nil {
		rec, err = e.App.FindFirstRecordByData("webhookProviders", "slug", key)
	}
	if err != nil {
		return e.NotFoundError("Webhook provider not found", err)
	}
	if err := e.App.Delete(rec); err != nil {
		return err
	}
	return e.JSON(http.StatusOK, map[string]any{"deleted": true})
}

func handleListWebhookConsumers(e *core.RequestEvent) error {
	if !HasMinRole(ResolveRequestRole(e, ""), "admin") {
		return e.ForbiddenError("Admin role required.", nil)
	}
	recs, err := e.App.FindRecordsByFilter("webhookConsumers", "", "name", 200, 0, dbx.Params{})
	if err != nil {
		return e.InternalServerError("Failed to list webhook consumers", err)
	}
	out := make([]map[string]any, 0, len(recs))
	for _, r := range recs {
		plain := DecryptWorkflowSecret(e.App, r.GetString("secret"))
		out = append(out, map[string]any{
			"id":           r.Id,
			"name":         r.GetString("name"),
			"url":          r.GetString("url"),
			"eventPattern": r.GetString("eventPattern"),
			"active":       r.GetBool("active"),
			"hasSecret":    plain != "",
			"secretMask":   MaskSecret(plain),
			"created":      r.GetString("created"),
		})
	}
	return e.JSON(http.StatusOK, map[string]any{"consumers": out})
}

func handleCreateWebhookConsumer(e *core.RequestEvent) error {
	if !HasMinRole(ResolveRequestRole(e, ""), "admin") {
		return e.ForbiddenError("Admin role required.", nil)
	}
	var body struct {
		Name         string `json:"name"`
		URL          string `json:"url"`
		EventPattern string `json:"eventPattern"`
		Secret       string `json:"secret"`
		Active       *bool  `json:"active"`
	}
	if err := e.BindBody(&body); err != nil || strings.TrimSpace(body.Name) == "" || strings.TrimSpace(body.URL) == "" {
		return e.BadRequestError("name and url are required", err)
	}
	u, err := url.ParseRequestURI(strings.TrimSpace(body.URL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return e.BadRequestError("url must be a valid http/https URL", err)
	}
	col, err := e.App.FindCollectionByNameOrId("webhookConsumers")
	if err != nil {
		return err
	}
	rec := core.NewRecord(col)
	rec.Set("name", strings.TrimSpace(body.Name))
	rec.Set("url", strings.TrimSpace(body.URL))
	rec.Set("eventPattern", defaultString(strings.TrimSpace(body.EventPattern), "*"))
	if body.Secret != "" {
		rec.Set("secret", EncryptSecretValue(e.App, body.Secret))
	}
	rec.Set("active", body.Active == nil || *body.Active)
	if err := e.App.Save(rec); err != nil {
		return e.BadRequestError("Failed to save webhook consumer", err)
	}
	return e.JSON(http.StatusOK, map[string]any{
		"id": rec.Id, "name": rec.GetString("name"), "url": rec.GetString("url"),
		"eventPattern": rec.GetString("eventPattern"), "active": rec.GetBool("active"),
	})
}

func handleDeleteWebhookConsumer(e *core.RequestEvent) error {
	if !HasMinRole(ResolveRequestRole(e, ""), "admin") {
		return e.ForbiddenError("Admin role required.", nil)
	}
	key := e.Request.PathValue("id")
	rec, err := e.App.FindRecordById("webhookConsumers", key)
	if err != nil {
		rec, err = e.App.FindFirstRecordByData("webhookConsumers", "name", key)
	}
	if err != nil {
		return e.NotFoundError("Webhook consumer not found", err)
	}
	if err := e.App.Delete(rec); err != nil {
		return err
	}
	return e.JSON(http.StatusOK, map[string]any{"deleted": true})
}

func handleReplayWebhookDelivery(e *core.RequestEvent) error {
	if !HasMinRole(ResolveRequestRole(e, ""), "admin") {
		return e.ForbiddenError("Admin role required.", nil)
	}
	rec, err := e.App.FindRecordById("webhookDeliveries", e.Request.PathValue("id"))
	if err != nil {
		return e.NotFoundError("Webhook delivery not found", err)
	}
	deliverWebhookRecord(e.App, rec, "")
	return e.JSON(http.StatusOK, map[string]any{"replayed": true, "delivery": rec})
}
