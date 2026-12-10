package hooks

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/routine"
)

var webhookRetryBackoffs = []time.Duration{
	2 * time.Second,
	8 * time.Second,
	32 * time.Second,
	128 * time.Second,
}

func webhookBackoffDuration(attempt int) time.Duration {
	if attempt <= 0 {
		return webhookRetryBackoffs[0]
	}
	idx := attempt - 1
	if idx >= len(webhookRetryBackoffs) {
		return webhookRetryBackoffs[len(webhookRetryBackoffs)-1]
	}
	return webhookRetryBackoffs[idx]
}

func signOutboundWebhook(secret string, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func lookupConsumerSecret(app core.App, consumerName string) string {
	rec, err := app.FindFirstRecordByData("webhookConsumers", "name", consumerName)
	if err != nil {
		return ""
	}
	return DecryptWorkflowSecret(app, rec.GetString("secret"))
}

// deliverWebhookRecord performs a single HTTP POST attempt and updates the delivery record.
func deliverWebhookRecord(app core.App, rec *core.Record, secretOverride string) {
	payload := []byte(rec.GetString("payload"))
	req, err := http.NewRequest(http.MethodPost, rec.GetString("targetUrl"), bytes.NewReader(payload))
	if err != nil {
		markDeliveryFailure(app, rec, 0, err.Error())
		return
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-MW-Event-Id", rec.GetString("eventId"))
	req.Header.Set("X-MW-Event-Type", rec.GetString("eventType"))
	req.Header.Set("X-MW-Delivery-Id", rec.Id)
	req.Header.Set("Idempotency-Key", sha256HexBytes([]byte(rec.GetString("consumer")+":"+rec.GetString("eventId"))))

	secret := secretOverride
	if secret == "" {
		secret = lookupConsumerSecret(app, rec.GetString("consumer"))
	}
	if secret != "" {
		req.Header.Set("X-Webhook-Signature", signOutboundWebhook(secret, payload))
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		markDeliveryFailure(app, rec, 0, err.Error())
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		rec.Set("status", "delivered")
		rec.Set("attempts", rec.GetInt("attempts")+1)
		rec.Set("lastStatus", resp.StatusCode)
		rec.Set("lastError", "")
		rec.Set("nextRetryAt", "")
		rec.Set("deliveredAt", time.Now().UTC().Format(time.RFC3339Nano))
		_ = app.Save(rec)
		return
	}

	errSnippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	errMsg := fmt.Sprintf("HTTP %d", resp.StatusCode)
	if trimmed := strings.TrimSpace(string(errSnippet)); trimmed != "" {
		errMsg += ": " + trimmed
	}
	markDeliveryFailure(app, rec, resp.StatusCode, errMsg)
}

func markDeliveryFailure(app core.App, rec *core.Record, statusCode int, errMsg string) {
	attempts := rec.GetInt("attempts") + 1
	maxAttempts := rec.GetInt("maxAttempts")
	if maxAttempts <= 0 {
		maxAttempts = 5
	}
	if len(errMsg) > 1900 {
		errMsg = errMsg[:1900]
	}

	rec.Set("attempts", attempts)
	rec.Set("lastStatus", statusCode)
	rec.Set("lastError", errMsg)

	if attempts >= maxAttempts {
		rec.Set("status", "dlq")
		rec.Set("nextRetryAt", "")
	} else {
		rec.Set("status", "failed")
		rec.Set("nextRetryAt", time.Now().UTC().Add(webhookBackoffDuration(attempts)).Format(time.RFC3339Nano))
	}
	_ = app.Save(rec)
}

func dispatchWebhookDelivery(app core.App, rec *core.Record, consumerSecret string) {
	routine.FireAndForget(func() {
		deliverWebhookRecord(app, rec, consumerSecret)
	})
}

// ProcessWebhookRetries dispatches any due failed deliveries.
func ProcessWebhookRetries(app core.App, now time.Time) {
	recs, err := app.FindRecordsByFilter(
		"webhookDeliveries",
		"status = 'failed'",
		"created",
		50,
		0,
		dbx.Params{},
	)
	if err != nil || len(recs) == 0 {
		return
	}
	for _, rec := range recs {
		rawNext := strings.TrimSpace(rec.GetString("nextRetryAt"))
		if rawNext != "" {
			if t, err := time.Parse(time.RFC3339Nano, rawNext); err == nil && t.After(now) {
				continue
			}
		}
		deliverWebhookRecord(app, rec, "")
	}
}

func startWebhookRetryTicker(app core.App) {
	ctx, cancel := context.WithCancel(context.Background())
	app.OnTerminate().Bind(&hook.Handler[*core.TerminateEvent]{
		Id:       "__webhookBrokerTerminate__",
		Priority: 999,
		Func: func(e *core.TerminateEvent) error {
			cancel()
			return e.Next()
		},
	})

	routine.FireAndForget(func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				ProcessWebhookRetries(app, now)
			}
		}
	})
}
