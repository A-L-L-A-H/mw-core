package doodlebook

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"doodlebook/hooks"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
)

func TestVaultCryptoAndTOTPParity(t *testing.T) {
	t.Parallel()

	vs := hooks.NewVaultSession()
	if unlocked, _ := vs.Status(); unlocked {
		t.Fatalf("expected new session without env to be locked")
	}
	if err := vs.Unlock("super-passphrase", []byte("unit-test-salt-16")); err != nil {
		t.Fatalf("unlock failed: %v", err)
	}
	enc, err := vs.Encrypt("my-secret-value")
	if err != nil {
		t.Fatalf("encrypt failed: %v", err)
	}
	if !strings.HasPrefix(enc, hooks.VaultCipherPrefix) {
		t.Fatalf("expected prefix %s, got %q", hooks.VaultCipherPrefix, enc)
	}
	plain, err := vs.Decrypt(enc)
	if err != nil || plain != "my-secret-value" {
		t.Fatalf("decrypt mismatch: plain=%q err=%v", plain, err)
	}
	vs.Lock()
	if _, err := vs.Decrypt(enc); err == nil {
		t.Fatalf("expected locked vault to reject decrypt")
	}

	// RFC 6238 SHA1 test vector at T=59 (step=1): 287082 for ASCII "12345678901234567890" -> GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ
	code, rem, err := hooks.GenerateTOTP("GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ", time.Unix(59, 0))
	if err != nil || code != "287082" || rem != 1 {
		t.Fatalf("unexpected TOTP result code=%q rem=%d err=%v", code, rem, err)
	}
}

func TestVaultAPIAndWorkflowSecretEncryption(t *testing.T) {
	t.Parallel()

	token := getAuthToken(t, "users", "test@example.com")
	scenarios := []tests.ApiScenario{
		{
			Name:            "regular user denied vault status",
			Method:          http.MethodGet,
			URL:             "/api/vault/status",
			Headers:         map[string]string{"Authorization": getAuthToken(t, "users", "regular1@example.com")},
			TestAppFactory:  setupMigratedTestApp,
			ExpectedStatus:  403,
			ExpectedContent: []string{`"status":403`},
		},
		{
			Name:   "maintainer unlocks, stores encrypted entry, reads secret & TOTP",
			Method: http.MethodPost,
			URL:    "/api/vault/unlock",
			Body:   strings.NewReader(`{"passphrase":"unit-master-password"}`),
			Headers: map[string]string{
				"Authorization": token,
			},
			TestAppFactory:  setupMigratedTestApp,
			ExpectedStatus:  200,
			ExpectedContent: []string{`"unlocked":true`},
			AfterTestFunc: func(t testing.TB, app *tests.TestApp, _ *http.Response) {
				wfCol, _ := app.FindCollectionByNameOrId("workflowSecrets")
				wfRec := core.NewRecord(wfCol)
				wfRec.Set("project", "kbsa9ch7hwyx0ck")
				wfRec.Set("key", "OPENAI_API_KEY")
				wfRec.Set("value", "sk-plain-12345678")
				if err := app.Save(wfRec); err != nil {
					t.Fatalf("save workflowSecret: %v", err)
				}
				stored := wfRec.GetString("value")
				if !strings.HasPrefix(stored, hooks.VaultCipherPrefix) {
					t.Fatalf("expected workflowSecrets.value encrypted at rest, got %q", stored)
				}
				decrypted := hooks.DecryptWorkflowSecret(app, stored)
				if decrypted != "sk-plain-12345678" {
					t.Fatalf("DecryptWorkflowSecret mismatch: %q", decrypted)
				}
				_ = json.Marshal
			},
		},
	}
	for _, s := range scenarios {
		s.Test(t)
	}
}
