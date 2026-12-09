package hooks

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

type pendingWebhookDispatch struct {
	delivery *core.Record
	secret   string
}

// WebhookBroker registers webhook ingestion, delivery management, and retry background tasks.
func WebhookBroker(app core.App) {
	bindWebhookSecretEncryption(app)

	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		startWebhookRetryTicker(se.App)

		se.Router.POST("/webhooks/{provider}", handleWebhookIngest)
		se.Router.GET("/deliveries", handleListDeliveries)

		api := se.Router.Group("/api/webhooks")
		api.GET("/providers", handleListWebhookProviders)
		api.POST("/providers", handleUpsertWebhookProvider)
		api.DELETE("/providers/{id}", handleDeleteWebhookProvider)
		api.GET("/consumers", handleListWebhookConsumers)
		api.POST("/consumers", handleCreateWebhookConsumer)
		api.DELETE("/consumers/{id}", handleDeleteWebhookConsumer)
		api.POST("/deliveries/{id}/replay", handleReplayWebhookDelivery)

		return se.Next()
	})
}

func bindWebhookSecretEncryption(app core.App) {
	hookFn := func(e *core.RecordEvent) error {
		if sec := e.Record.GetString("secret"); sec != "" {
			e.Record.Set("secret", EncryptSecretValue(e.App, sec))
		}
		return e.Next()
	}
	for _, col := range []string{"webhookProviders", "webhookConsumers"} {
		app.OnRecordCreate(col).BindFunc(hookFn)
		app.OnRecordUpdate(col).BindFunc(hookFn)
	}
}

func isWebhookAdminKeyValid(provided string) bool {
	expected := strings.TrimSpace(os.Getenv("WEBHOOK_ADMIN_KEY"))
	if expected == "" || strings.TrimSpace(provided) == "" {
		return false
	}
	h1 := sha256.Sum256([]byte(provided))
	h2 := sha256.Sum256([]byte(expected))
	return subtle.ConstantTimeCompare(h1[:], h2[:]) == 1
}

func handleWebhookIngest(e *core.RequestEvent) error {
	slug := e.Request.PathValue("provider")
	prov, err := e.App.FindFirstRecordByData("webhookProviders", "slug", slug)
	if err != nil || !prov.GetBool("active") {
		return e.JSON(http.StatusNotFound, map[string]any{"error": "unknown_provider"})
	}

	rawBody, err := io.ReadAll(io.LimitReader(e.Request.Body, 5<<20))
	if err != nil || len(rawBody) == 0 {
		return e.JSON(http.StatusBadRequest, map[string]any{"error": "invalid_json"})
	}
	var body map[string]any
	if err := json.Unmarshal(rawBody, &body); err != nil || body == nil {
		return e.JSON(http.StatusBadRequest, map[string]any{"error": "invalid_json"})
	}

	secret := DecryptWorkflowSecret(e.App, prov.GetString("secret"))
	if !VerifyWebhookSignature(prov.GetString("providerType"), secret, rawBody, body, e.Request.Header) {
		return e.JSON(http.StatusUnauthorized, map[string]any{"error": "invalid_signature"})
	}

	event := NormalizeWebhookEvent(slug, prov.GetString("providerType"), rawBody, body, time.Now())
	payloadBytes, err := json.Marshal(event)
	if err != nil {
		return e.InternalServerError("Failed to serialize webhook event", err)
	}

	existing, _ := e.App.FindRecordsByFilter("webhookDeliveries", "eventId = {:eid}", "", 200, 0, dbx.Params{"eid": event.EventID})
	seenConsumers := make(map[string]bool, len(existing))
	for _, r := range existing {
		seenConsumers[r.GetString("consumer")] = true
	}

	consumers, err := e.App.FindRecordsByFilter("webhookConsumers", "active = true", "created", 200, 0, dbx.Params{})
	if err != nil {
		return e.InternalServerError("Failed to load consumers", err)
	}
	var matched []*core.Record
	for _, c := range consumers {
		if WebhookEventMatches(c.GetString("eventPattern"), event.EventType) {
			matched = append(matched, c)
		}
	}

	if len(matched) == 0 {
		if len(existing) > 0 {
			return e.JSON(http.StatusOK, map[string]any{"duplicate": true})
		}
		return e.JSON(http.StatusAccepted, map[string]any{"accepted": true, "deliveries": 0})
	}

	delCol, err := e.App.FindCollectionByNameOrId("webhookDeliveries")
	if err != nil {
		return err
	}

	var toDispatch []pendingWebhookDispatch
	for _, c := range matched {
		cName := defaultString(c.GetString("name"), c.Id)
		if seenConsumers[cName] {
			continue
		}
		rec := core.NewRecord(delCol)
		rec.Set("eventId", event.EventID)
		rec.Set("provider", slug)
		rec.Set("eventType", event.EventType)
		rec.Set("consumer", cName)
		rec.Set("targetUrl", c.GetString("url"))
		rec.Set("payload", string(payloadBytes))
		rec.Set("status", "pending")
		rec.Set("attempts", 0)
		rec.Set("maxAttempts", 5)
		if err := e.App.Save(rec); err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "unique") {
				continue
			}
			return e.InternalServerError("Failed to record webhook delivery", err)
		}
		seenConsumers[cName] = true
		toDispatch = append(toDispatch, pendingWebhookDispatch{
			delivery: rec,
			secret:   DecryptWorkflowSecret(e.App, c.GetString("secret")),
		})
	}

	if len(toDispatch) == 0 {
		return e.JSON(http.StatusOK, map[string]any{"duplicate": true})
	}
	for _, item := range toDispatch {
		dispatchWebhookDelivery(e.App, item.delivery, item.secret)
	}
	return e.JSON(http.StatusAccepted, map[string]any{"accepted": true, "deliveries": len(toDispatch)})
}

func handleListDeliveries(e *core.RequestEvent) error {
	if !isWebhookAdminKeyValid(e.Request.Header.Get("X-Admin-Key")) && !HasMinRole(ResolveRequestRole(e, ""), "operator") {
		return e.ForbiddenError("Operator role or valid X-Admin-Key required.", nil)
	}
	q := e.Request.URL.Query()
	limit := 50
	if rawLim, err := strconv.Atoi(q.Get("limit")); err == nil && rawLim > 0 {
		if rawLim > 200 {
			rawLim = 200
		}
		limit = rawLim
	}
	var clauses []string
	params := dbx.Params{}
	if st := strings.TrimSpace(q.Get("status")); st != "" {
		clauses = append(clauses, "status = {:st}")
		params["st"] = st
	}
	if cons := strings.TrimSpace(q.Get("consumer")); cons != "" {
		clauses = append(clauses, "consumer = {:c}")
		params["c"] = cons
	}
	recs, err := e.App.FindRecordsByFilter("webhookDeliveries", strings.Join(clauses, " && "), "-created", limit, 0, params)
	if err != nil {
		return e.InternalServerError("Failed to load deliveries", err)
	}
	return e.JSON(http.StatusOK, map[string]any{"deliveries": recs})
}
