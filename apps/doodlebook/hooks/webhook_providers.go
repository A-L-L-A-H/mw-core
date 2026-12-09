package hooks

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// NormalizedWebhookEvent is the canonical event envelope delivered to consumers.
type NormalizedWebhookEvent struct {
	EventID    string `json:"event_id"`
	EventType  string `json:"event_type"`
	AppID      string `json:"app_id"`
	TenantID   string `json:"tenant_id"`
	Data       any    `json:"data"`
	OccurredAt string `json:"occurred_at"`
}

func sha256HexBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func timingSafeEqualHex(a, b string) bool {
	left := []byte(strings.ToLower(strings.TrimSpace(a)))
	right := []byte(strings.ToLower(strings.TrimSpace(b)))
	if len(left) == 0 || len(left) != len(right) {
		return false
	}
	return subtle.ConstantTimeCompare(left, right) == 1
}

func isHex64(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func stripSha256Prefix(sig string) string {
	s := strings.TrimSpace(sig)
	if strings.HasPrefix(strings.ToLower(s), "sha256=") {
		return s[len("sha256="):]
	}
	return s
}

func jsonStringField(body map[string]any, key string) string {
	if body == nil {
		return ""
	}
	v, ok := body[key]
	if !ok || v == nil {
		return ""
	}
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return s
}

// VerifyWebhookSignature validates provider signatures using constant-time comparison.
func VerifyWebhookSignature(providerType, secret string, rawBody []byte, body map[string]any, headers http.Header) bool {
	if secret == "" {
		return false
	}
	switch providerType {
	case "midtrans":
		provided := jsonStringField(body, "signature_key")
		if provided == "" {
			return false
		}
		raw := jsonStringField(body, "order_id") +
			jsonStringField(body, "status_code") +
			jsonStringField(body, "gross_amount") +
			secret
		sum := sha512.Sum512([]byte(raw))
		return timingSafeEqualHex(provided, hex.EncodeToString(sum[:]))

	case "mw-pay-outbox":
		provided := headers.Get("X-Webhook-Signature")
		if provided == "" {
			provided = headers.Get("X-Mw-Pay-Signature")
		}
		norm := stripSha256Prefix(provided)
		if !isHex64(norm) {
			return false
		}
		buf := make([]byte, 0, len(rawBody)+len(secret))
		buf = append(buf, rawBody...)
		buf = append(buf, secret...)
		return timingSafeEqualHex(norm, sha256HexBytes(buf))

	case "hmac-sha256":
		provided := stripSha256Prefix(headers.Get("X-Webhook-Signature"))
		if !isHex64(provided) {
			return false
		}
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(rawBody)
		return timingSafeEqualHex(provided, hex.EncodeToString(mac.Sum(nil)))

	default:
		return false
	}
}

// NormalizeWebhookEvent builds the canonical event envelope from a verified provider payload.
func NormalizeWebhookEvent(providerSlug, providerType string, rawBody []byte, body map[string]any, now time.Time) NormalizedWebhookEvent {
	eventID := jsonStringField(body, "event_id")
	if eventID == "" {
		eventID = sha256HexBytes(rawBody)
	}

	var eventType, defaultApp string
	switch providerType {
	case "midtrans":
		defaultApp = "mw-pay"
		if ts := jsonStringField(body, "transaction_status"); ts != "" {
			eventType = "midtrans." + ts
		} else if et := jsonStringField(body, "event_type"); et != "" {
			eventType = et
		} else {
			eventType = "midtrans.notification"
		}
	case "mw-pay-outbox":
		defaultApp = "mw-pay"
		eventType = defaultString(jsonStringField(body, "event_type"), "mw-pay-outbox.event")
	default:
		defaultApp = providerSlug
		eventType = defaultString(jsonStringField(body, "event_type"), providerSlug+".event")
	}

	data := body["data"]
	if data == nil {
		data = body
	}

	return NormalizedWebhookEvent{
		EventID:    eventID,
		EventType:  eventType,
		AppID:      defaultString(jsonStringField(body, "app_id"), defaultApp),
		TenantID:   jsonStringField(body, "tenant_id"),
		Data:       data,
		OccurredAt: defaultString(jsonStringField(body, "occurred_at"), now.UTC().Format(time.RFC3339Nano)),
	}
}

// WebhookEventMatches reports whether eventType matches pattern (exact, trailing *, or comma-separated list).
func WebhookEventMatches(pattern, eventType string) bool {
	for _, part := range strings.Split(pattern, ",") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if p == "*" {
			return true
		}
		if strings.HasSuffix(p, "*") {
			if strings.HasPrefix(eventType, strings.TrimSuffix(p, "*")) {
				return true
			}
			continue
		}
		if p == eventType {
			return true
		}
	}
	return false
}

// EncryptSecretValue encrypts a secret using the active VaultSession when unlocked.
func EncryptSecretValue(app core.App, raw string) string {
	if raw == "" || strings.HasPrefix(raw, VaultCipherPrefix) {
		return raw
	}
	vs := GetVaultSession(app)
	if unlocked, _ := vs.Status(); unlocked {
		if enc, err := vs.Encrypt(raw); err == nil {
			return enc
		}
	}
	return raw
}
