package doodlebook

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"doodlebook/hooks"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
)

func seedWebhookProvider(tb testing.TB, app *tests.TestApp, slug, pType, secret string) {
	col, err := app.FindCollectionByNameOrId("webhookProviders")
	if err != nil {
		tb.Fatalf("missing webhookProviders: %v", err)
	}
	rec := core.NewRecord(col)
	rec.Set("slug", slug)
	rec.Set("providerType", pType)
	rec.Set("secret", secret)
	rec.Set("active", true)
	if err := app.Save(rec); err != nil {
		tb.Fatalf("save webhookProvider: %v", err)
	}
}

func seedWebhookConsumer(tb testing.TB, app *tests.TestApp, name, url, pattern, secret string) {
	col, err := app.FindCollectionByNameOrId("webhookConsumers")
	if err != nil {
		tb.Fatalf("missing webhookConsumers: %v", err)
	}
	rec := core.NewRecord(col)
	rec.Set("name", name)
	rec.Set("url", url)
	rec.Set("eventPattern", pattern)
	rec.Set("secret", secret)
	rec.Set("active", true)
	if err := app.Save(rec); err != nil {
		tb.Fatalf("save webhookConsumer: %v", err)
	}
}

func sha512Hex(s string) string { sum := sha512.Sum512([]byte(s)); return hex.EncodeToString(sum[:]) }
func sha256HexStr(s string) string { sum := sha256.Sum256([]byte(s)); return hex.EncodeToString(sum[:]) }
func hmacSha256Hex(secret, body string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return hex.EncodeToString(mac.Sum(nil))
}

func TestWebhookBrokerSignaturesFanOutAndDedupe(t *testing.T) {
	t.Setenv("DOODLEBOOK_VAULT_KEY", "unit-webhook-vault-key")

	deliveredCh := make(chan string, 4)
	consumerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var env hooks.NormalizedWebhookEvent
		_ = json.Unmarshal(raw, &env)
		if r.Header.Get("X-Webhook-Signature") != "sha256="+hmacSha256Hex("cons-secret-1", string(raw)) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusOK)
		deliveredCh <- env.EventType
	}))
	defer consumerSrv.Close()

	midBody := `{"order_id":"ord-100","status_code":"200","gross_amount":"50000.00","transaction_status":"settlement","signature_key":"` + sha512Hex("ord-10020050000.00mid-secret") + `"}`
	midBad := `{"order_id":"ord-100","status_code":"200","gross_amount":"50000.00","transaction_status":"settlement","signature_key":"badhex"}`
	outboxBody := `{"event_type":"mw-pay-outbox.paid","tenant_id":"t1","data":{"amount":100}}`
	hmacBody := `{"event_type":"github.push","data":{"ref":"refs/heads/dev"}}`

	setupFanOut := func(tb testing.TB) *tests.TestApp {
		app := setupMigratedTestApp(tb)
		seedWebhookProvider(tb, app, "midtrans", "midtrans", "mid-secret")
		seedWebhookProvider(tb, app, "mw-pay-outbox", "mw-pay-outbox", "pay-secret")
		seedWebhookProvider(tb, app, "github", "hmac-sha256", "gh-secret")
		seedWebhookConsumer(tb, app, "ledger-hook", consumerSrv.URL, "midtrans.*,mw-pay-outbox.*,github.*", "cons-secret-1")
		return app
	}

	(&tests.ApiScenario{
		Name: "midtrans invalid signature 401", Method: http.MethodPost, URL: "/webhooks/midtrans",
		Body: strings.NewReader(midBad), TestAppFactory: setupFanOut, ExpectedStatus: 401, ExpectedContent: []string{`"invalid_signature"`},
	}).Test(t)

	(&tests.ApiScenario{
		Name: "mw-pay-outbox invalid signature 401", Method: http.MethodPost, URL: "/webhooks/mw-pay-outbox",
		Body: strings.NewReader(outboxBody), Headers: map[string]string{"X-Webhook-Signature": strings.Repeat("0", 64)},
		TestAppFactory: setupFanOut, ExpectedStatus: 401, ExpectedContent: []string{`"invalid_signature"`},
	}).Test(t)

	(&tests.ApiScenario{
		Name: "hmac-sha256 valid signature accepts", Method: http.MethodPost, URL: "/webhooks/github",
		Body: strings.NewReader(hmacBody), Headers: map[string]string{"X-Webhook-Signature": "sha256=" + hmacSha256Hex("gh-secret", hmacBody)},
		TestAppFactory: setupFanOut, ExpectedStatus: 202, ExpectedContent: []string{`"accepted":true`, `"deliveries":1`},
		AfterTestFunc: func(tb testing.TB, _ *tests.TestApp, _ *http.Response) {
			select {
			case ev := <-deliveredCh:
				if ev != "github.push" {
					tb.Fatalf("expected github.push, got %q", ev)
				}
			case <-time.After(3 * time.Second):
				tb.Fatalf("timed out waiting for hmac delivery")
			}
		},
	}).Test(t)

	(&tests.ApiScenario{
		Name: "mw-pay-outbox valid signature accepts and fans out", Method: http.MethodPost, URL: "/webhooks/mw-pay-outbox",
		Body: strings.NewReader(outboxBody), Headers: map[string]string{"X-Mw-Pay-Signature": "sha256=" + sha256HexStr(outboxBody+"pay-secret")},
		TestAppFactory: setupFanOut, ExpectedStatus: 202, ExpectedContent: []string{`"accepted":true`, `"deliveries":1`},
		AfterTestFunc: func(tb testing.TB, _ *tests.TestApp, _ *http.Response) {
			select {
			case ev := <-deliveredCh:
				if ev != "mw-pay-outbox.paid" {
					tb.Fatalf("unexpected delivered event type %q", ev)
				}
			case <-time.After(3 * time.Second):
				tb.Fatalf("timed out waiting for async webhook delivery")
			}
		},
	}).Test(t)

	(&tests.ApiScenario{
		Name: "midtrans valid fan-out and duplicate suppression", Method: http.MethodPost, URL: "/webhooks/midtrans",
		Body: strings.NewReader(midBody), TestAppFactory: setupFanOut, ExpectedStatus: 202, ExpectedContent: []string{`"accepted":true`, `"deliveries":1`},
		AfterTestFunc: func(tb testing.TB, app *tests.TestApp, _ *http.Response) {
			select {
			case ev := <-deliveredCh:
				if ev != "midtrans.settlement" {
					tb.Fatalf("unexpected midtrans eventType %q", ev)
				}
			case <-time.After(3 * time.Second):
				tb.Fatalf("timed out waiting for midtrans delivery")
			}
			prov, _ := app.FindFirstRecordByData("webhookProviders", "slug", "midtrans")
			if !strings.HasPrefix(prov.GetString("secret"), hooks.VaultCipherPrefix) {
				tb.Fatalf("expected encrypted provider secret, got %q", prov.GetString("secret"))
			}
			(&tests.ApiScenario{
				Name: "duplicate event suppressed", Method: http.MethodPost, URL: "/webhooks/midtrans",
				Body: strings.NewReader(midBody), TestAppFactory: func(_ testing.TB) *tests.TestApp { return app },
				DisableTestAppCleanup: true, ExpectedStatus: 200, ExpectedContent: []string{`"duplicate":true`},
			}).Test(t)
		},
	}).Test(t)
}

func TestWebhookBrokerRBACAndReplay(t *testing.T) {
	t.Setenv("WEBHOOK_ADMIN_KEY", "test-wh-admin-key")
	viewerToken := getAuthToken(t, "users", "regular1@example.com")
	operatorToken := getAuthToken(t, "users", "regular2@example.com")
	adminToken := getAuthToken(t, "users", "test@example.com")

	var failFirst atomic.Bool
	failFirst.Store(true)
	replaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if failFirst.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer replaySrv.Close()

	setupRBAC := func(tb testing.TB) *tests.TestApp {
		app := setupMigratedTestApp(tb)
		seedMemberRole(tb, app, "kbsa9ch7hwyx0ck", "regular2@example.com", "operator")
		col, _ := app.FindCollectionByNameOrId("webhookDeliveries")
		rec := core.NewRecord(col)
		rec.Set("eventId", "ev-replay-1")
		rec.Set("provider", "midtrans")
		rec.Set("eventType", "midtrans.settlement")
		rec.Set("consumer", "target-1")
		rec.Set("targetUrl", replaySrv.URL)
		rec.Set("payload", `{"event_id":"ev-replay-1","event_type":"midtrans.settlement"}`)
		rec.Set("status", "dlq")
		rec.Set("attempts", 5)
		rec.Set("maxAttempts", 5)
		if err := app.Save(rec); err != nil {
			tb.Fatalf("seed delivery: %v", err)
		}
		return app
	}

	(&tests.ApiScenario{
		Name: "viewer denied on /deliveries", Method: http.MethodGet, URL: "/deliveries",
		Headers: map[string]string{"Authorization": viewerToken}, TestAppFactory: setupRBAC,
		ExpectedStatus: 403, ExpectedContent: []string{`"status":403`},
	}).Test(t)

	(&tests.ApiScenario{
		Name: "viewer denied on /api/webhooks/providers", Method: http.MethodGet, URL: "/api/webhooks/providers",
		Headers: map[string]string{"Authorization": viewerToken}, TestAppFactory: setupRBAC,
		ExpectedStatus: 403, ExpectedContent: []string{`"status":403`},
	}).Test(t)

	(&tests.ApiScenario{
		Name: "operator allowed on /deliveries", Method: http.MethodGet, URL: "/deliveries",
		Headers: map[string]string{"Authorization": operatorToken}, TestAppFactory: setupRBAC,
		ExpectedStatus: 200, ExpectedContent: []string{`"ev-replay-1"`},
	}).Test(t)

	(&tests.ApiScenario{
		Name: "X-Admin-Key allowed on /deliveries", Method: http.MethodGet, URL: "/deliveries",
		Headers: map[string]string{"X-Admin-Key": "test-wh-admin-key"}, TestAppFactory: setupRBAC,
		ExpectedStatus: 200, ExpectedContent: []string{`"ev-replay-1"`},
	}).Test(t)

	(&tests.ApiScenario{
		Name: "admin creates provider and replays failed delivery", Method: http.MethodPost, URL: "/api/webhooks/providers",
		Body: strings.NewReader(`{"slug":"custom-hmac","providerType":"hmac-sha256","secret":"s1"}`),
		Headers: map[string]string{"Authorization": adminToken}, TestAppFactory: setupRBAC,
		ExpectedStatus: 200, ExpectedContent: []string{`"slug":"custom-hmac"`},
		AfterTestFunc: func(tb testing.TB, app *tests.TestApp, _ *http.Response) {
			rec, err := app.FindFirstRecordByData("webhookDeliveries", "eventId", "ev-replay-1")
			if err != nil {
				tb.Fatalf("find seeded delivery: %v", err)
			}
			failFirst.Store(false)
			(&tests.ApiScenario{
				Name: "admin replays delivery", Method: http.MethodPost, URL: "/api/webhooks/deliveries/" + rec.Id + "/replay",
				Headers: map[string]string{"Authorization": adminToken}, TestAppFactory: func(_ testing.TB) *tests.TestApp { return app },
				DisableTestAppCleanup: true, ExpectedStatus: 200, ExpectedContent: []string{`"replayed":true`, `"status":"delivered"`},
			}).Test(t)
		},
	}).Test(t)
}
