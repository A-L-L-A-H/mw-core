package webhost_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/A-L-L-A-H/mw-agyhost/internal/config"
)

// writeTestConfig writes a host configuration file with the given JSON body so
// the read-only config endpoint can be exercised against real values.
func writeTestConfig(t *testing.T, body string) {
	t.Helper()

	base, err := config.BaseDir()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(base, "config")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// isolateConfigDir points the config loader at a temporary directory for the
// duration of the test so a real user configuration can never leak into it.
func isolateConfigDir(t *testing.T) {
	t.Helper()

	base := t.TempDir()
	t.Setenv("LOCALAPPDATA", base)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, ".config"))
	t.Setenv("HOME", filepath.Join(base, "home"))
	t.Setenv("USERPROFILE", filepath.Join(base, "home"))
}

// TestConfigEndpointReturnsRealDisplayFields proves the read-only config
// endpoint reports the values that are actually configured on the host.
func TestConfigEndpointReturnsRealDisplayFields(t *testing.T) {
	isolateConfigDir(t)
	writeTestConfig(t, `{
  "version": 2,
  "host": {"data_dir": "/var/lib/agy-host"},
  "chat": {"default_provider": "ollama", "loopback_only": true},
  "reporting": {"enabled": true, "schedule": "07:15", "local_time": "07:15"},
  "safety": {"default_tier": 0, "safety_tier": 0, "egress": "deny"}
}`)

	ux := startUXServer(t, nil)
	res, body := ux.get(t, "/api/config")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for /api/config, got %d: %s", res.StatusCode, string(body))
	}
	if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("expected JSON content type, got %q", ct)
	}

	var cfg map[string]any
	if err := json.Unmarshal(body, &cfg); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	if cfg["report_schedule"] != "07:15" {
		t.Fatalf("expected the configured report schedule 07:15, got %v", cfg["report_schedule"])
	}
	if cfg["chat_backend"] != "ollama" {
		t.Fatalf("expected the configured chat backend ollama, got %v", cfg["chat_backend"])
	}
	if cfg["report_enabled"] != true {
		t.Fatalf("expected report_enabled true, got %v", cfg["report_enabled"])
	}
	if cfg["loopback_only"] != true {
		t.Fatalf("expected loopback_only true, got %v", cfg["loopback_only"])
	}
	// The fail-closed policy normalizes the safety posture; the endpoint must
	// report that posture truthfully rather than echoing a stored value.
	if cfg["egress"] != "deny" {
		t.Fatalf("expected egress deny, got %v", cfg["egress"])
	}
	if cfg["safety_tier"] != "Tier0-silent-read-only" {
		t.Fatalf("expected the normalized Tier0 safety tier, got %v", cfg["safety_tier"])
	}
	if cfg["mutations_allowed"] != false {
		t.Fatalf("expected mutations_allowed false, got %v", cfg["mutations_allowed"])
	}
	if cfg["telemetry"] != false {
		t.Fatalf("expected telemetry false, got %v", cfg["telemetry"])
	}

	dataDir, _ := cfg["data_dir"].(string)
	if dataDir == "" {
		t.Fatal("expected a non-empty data directory")
	}
}

// TestConfigEndpointLeaksNoSecrets proves the endpoint never returns secret
// material, even when the on-disk configuration contains secret-looking
// fields and credential-bearing URLs.
func TestConfigEndpointLeaksNoSecrets(t *testing.T) {
	isolateConfigDir(t)
	const secret = "sk-live-SUPER-SECRET-VALUE-123"
	const password = "hunter2-plaintext-password"
	const token = "ghp_EXAMPLETOKENVALUE0000000"
	writeTestConfig(t, `{
  "version": 2,
  "api_key": "`+secret+`",
  "apiKey": "`+secret+`",
  "token": "`+token+`",
  "password": "`+password+`",
  "secret": "`+secret+`",
  "chat": {
    "default_provider": "magpie",
    "loopback_only": true,
    "base_url": "https://user:`+password+`@api.example.com/v1",
    "api_key": "`+secret+`"
  },
  "safety": {"egress": "deny"}
}`)

	ux := startUXServer(t, nil)
	res, body := ux.get(t, "/api/config")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for /api/config, got %d: %s", res.StatusCode, string(body))
	}
	text := string(body)

	for _, value := range []string{secret, password, token} {
		if strings.Contains(text, value) {
			t.Fatalf("config endpoint leaked secret material %q: %s", value, text)
		}
	}
	// No secret-bearing field name may appear in the payload either. The
	// check runs against the JSON keys only, so a temporary data-directory
	// path that happens to contain a secret-looking word cannot fail it.
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	for key := range payload {
		lower := strings.ToLower(key)
		for _, forbidden := range []string{
			"api_key", "apikey", "api-key", "token", "password", "passwd", "secret",
			"credential", "authorization", "bearer", "base_url", "baseurl", "url",
		} {
			if strings.Contains(lower, forbidden) {
				t.Fatalf("config endpoint exposed forbidden field %q: %s", key, text)
			}
		}
	}
}

// TestConfigEndpointIsReadOnly proves the endpoint refuses mutations.
func TestConfigEndpointIsReadOnly(t *testing.T) {
	isolateConfigDir(t)
	ux := startUXServer(t, nil)

	req, err := http.NewRequest(http.MethodPost, ux.base+"/api/config", strings.NewReader(`{"egress":"allow"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", ux.base)
	req.Header.Set("X-CSRF-Token", ux.csrfToken)

	res, err := ux.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for POST /api/config, got %d", res.StatusCode)
	}
}

// TestConfigEndpointRequiresSessionCookie proves the endpoint is not public:
// it is only reachable by a host session, like every other API route.
func TestConfigEndpointRequiresSessionCookie(t *testing.T) {
	isolateConfigDir(t)
	ux := startUXServer(t, nil)

	// A fresh client without the session cookie must be refused.
	plain := &http.Client{}
	res, err := plain.Get(ux.base + "/api/config")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for an unauthenticated config request, got %d", res.StatusCode)
	}
}

// TestSettingsPageExposesConfigFacts proves the Settings page renders the
// fact targets that the config endpoint hydrates.
func TestSettingsPageExposesConfigFacts(t *testing.T) {
	isolateConfigDir(t)
	_, get := startServer(t)

	w := get("/settings")
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	body := w.Body.String()

	for _, id := range []string{
		"settings-safety-tier",
		"settings-egress",
		"settings-data-dir",
		"settings-report-schedule",
		"settings-chat-backend",
		"settings-theme",
		"settings-config-status",
	} {
		if !strings.Contains(body, `id="`+id+`"`) {
			t.Fatalf("settings page missing fact target %q", id)
		}
	}
	// The status region must be announced to assistive technology.
	if !strings.Contains(body, `id="settings-config-status"`) || !strings.Contains(body, `aria-live="polite"`) {
		t.Fatal("settings page missing polite live status region for the config facts")
	}
	// The backend picker stays informational: it must never look editable.
	backendStart := strings.Index(body, `id="chat-backend-fieldset"`)
	if backendStart == -1 {
		t.Fatal("settings page missing chat-backend-fieldset")
	}
	fieldsetTag := body[backendStart:]
	if !strings.Contains(fieldsetTag[:strings.Index(fieldsetTag, ">")], "disabled") {
		t.Fatal("the chat backend fieldset must stay disabled: the backend is read at startup")
	}
	// The facts must not ship placeholder values that look like real readings.
	if strings.Contains(body, "Loaded from the local host configuration") {
		t.Fatal("settings page still ships a placeholder data-directory fact")
	}
	if strings.Contains(body, "Scheduled by the local scheduler service") {
		t.Fatal("settings page still ships a placeholder report-schedule fact")
	}
}

// TestAppJSHydratesSettingsFactsFromConfig proves the client reads the
// read-only config endpoint and writes the values into the fact targets.
func TestAppJSHydratesSettingsFactsFromConfig(t *testing.T) {
	isolateConfigDir(t)
	_, get := startServer(t)

	w := get("/assets/app.js")
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 for app.js, got %d", w.Code)
	}
	body := w.Body.String()

	if !strings.Contains(body, `getJSON("/api/config")`) {
		t.Fatal("app.js does not read the read-only config endpoint")
	}
	if !strings.Contains(body, "initSettingsFacts") {
		t.Fatal("app.js missing initSettingsFacts")
	}
	// Each display field must be routed to its own fact target.
	for _, mapping := range []string{
		`setSettingsFact("settings-safety-tier", cfg.safety_tier)`,
		`setSettingsFact("settings-egress", egressLabel(cfg.egress, cfg.loopback_only))`,
		`setSettingsFact("settings-data-dir", cfg.data_dir)`,
		`setSettingsFact("settings-report-schedule", reportScheduleLabel(cfg.report_schedule, cfg.report_enabled))`,
		`setSettingsFact("settings-chat-backend", cfg.chat_backend)`,
		`setSettingsFact("settings-theme", storedTheme())`,
	} {
		if !strings.Contains(body, mapping) {
			t.Fatalf("app.js missing fact mapping %q", mapping)
		}
	}
	// The theme is a per-device preference and must never be requested from
	// the host configuration endpoint.
	if strings.Contains(body, `cfg.theme`) {
		t.Fatal("app.js must not read a theme field from the host configuration")
	}
	// Values are inserted as text, never as markup. The check looks for an
	// actual innerHTML assignment, not the word inside a comment.
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "//") {
			continue
		}
		if strings.Contains(trimmed, "innerHTML") {
			t.Fatalf("app.js must not use innerHTML to render config facts: %s", trimmed)
		}
	}
}
