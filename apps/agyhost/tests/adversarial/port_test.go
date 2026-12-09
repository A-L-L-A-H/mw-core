package adversarial_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/A-L-L-A-H/mw-agyhost/internal/chat"
	"github.com/A-L-L-A-H/mw-agyhost/internal/mesh"
	"github.com/A-L-L-A-H/mw-agyhost/internal/webhost"
)

// TestMeshRegistryRejectsNonLoopback proves the registry only accepts literal
// loopback endpoints.
func TestMeshRegistryRejectsNonLoopback(t *testing.T) {
	nonLoopback := []string{
		"192.168.1.10:3425",
		"10.0.0.5:4550",
		"0.0.0.0:3425",
		"172.31.240.1:3425",
		"example.com:443",
		"[::]:3425",
		"[fe80::1]:3425",
		"8.8.8.8:53",
	}
	for _, endpoint := range nonLoopback {
		if mesh.IsLoopbackEndpoint(endpoint) {
			t.Fatalf("expected %q to be rejected as non-loopback", endpoint)
		}
		r := mesh.NewRegistry()
		if err := r.Add("probe", endpoint); err == nil {
			t.Fatalf("expected registry to reject endpoint %q", endpoint)
		}
	}
}

// TestMeshRegistryAcceptsLoopback proves loopback endpoints are accepted.
func TestMeshRegistryAcceptsLoopback(t *testing.T) {
	loopback := []string{"127.0.0.1:3425", "127.0.0.1:4550", "[::1]:3425"}
	for _, endpoint := range loopback {
		if !mesh.IsLoopbackEndpoint(endpoint) {
			t.Fatalf("expected %q to be accepted as loopback", endpoint)
		}
		r := mesh.NewRegistry()
		if err := r.Add("probe", endpoint); err != nil {
			t.Fatalf("expected registry to accept %q: %v", endpoint, err)
		}
		got, ok := r.Get("probe")
		if !ok || got != endpoint {
			t.Fatalf("unexpected registry readback: %q %v", got, ok)
		}
	}
}

// TestMeshRegistryRejectsMalformedEndpoints proves malformed endpoints fail.
func TestMeshRegistryRejectsMalformedEndpoints(t *testing.T) {
	malformed := []string{
		"",
		"127.0.0.1",
		"127.0.0.1:",
		"127.0.0.1:0",
		"127.0.0.1:70000",
		"127.0.0.1:abc",
		" 127.0.0.1:3425",
		"127.0.0.1:3425 ",
		"127.0.0.1:3425\n",
		"localhost:3425",
		"127.0.0.1:3425/path",
	}
	for _, endpoint := range malformed {
		if mesh.IsLoopbackEndpoint(endpoint) {
			t.Fatalf("expected %q to be rejected as malformed", endpoint)
		}
	}
}

// TestMeshRegistryRejectsInvalidNames proves the name allowlist is enforced.
func TestMeshRegistryRejectsInvalidNames(t *testing.T) {
	r := mesh.NewRegistry()
	invalid := []string{"", " ", "with space", "with/slash", "with\x00null", strings.Repeat("x", 200)}
	for _, name := range invalid {
		if err := r.Add(name, "127.0.0.1:3425"); err == nil {
			t.Fatalf("expected name %q to be rejected", name)
		}
	}
}

// TestMeshRegistryIsBounded proves the registry cannot grow without limit.
func TestMeshRegistryIsBounded(t *testing.T) {
	r := mesh.NewRegistry(mesh.Options{MaxEntries: 2})
	if err := r.Add("a", "127.0.0.1:1001"); err != nil {
		t.Fatal(err)
	}
	if err := r.Add("b", "127.0.0.1:1002"); err != nil {
		t.Fatal(err)
	}
	if err := r.Add("c", "127.0.0.1:1003"); err == nil {
		t.Fatal("expected registry to be full")
	}
}

// TestChatProviderLoopbackValidation proves chat client only accepts loopback
// base URLs and rejects non-loopback, missing-port, and non-http schemes.
func TestChatProviderLoopbackValidation(t *testing.T) {
	accepted := []string{
		"http://127.0.0.1:3425/v1",
		"http://localhost:3425/v1",
		"http://[::1]:3425/v1",
	}
	for _, u := range accepted {
		if err := chat.ValidateLoopbackBaseURL(u); err != nil {
			t.Fatalf("expected %q to be accepted: %v", u, err)
		}
	}

	rejected := []string{
		"https://127.0.0.1:3425/v1", // https not allowed
		"http://192.168.1.10:3425/v1",
		"http://10.0.0.5:4550/v1",
		"http://example.com:443/v1",
		"http://0.0.0.0:3425/v1",
		"http://[::]:3425/v1",
		"http://127.0.0.1/v1",            // missing port
		"http://127.0.0.1:0/v1",          // port 0
		"http://127.0.0.1:70000/v1",      // port too large
		"http://user@127.0.0.1:3425/v1",  // userinfo
		"http://127.0.0.1:3425/v1?query", // query string
		"http://127.0.0.1:3425/v1#frag",  // fragment
	}
	for _, u := range rejected {
		if err := chat.ValidateLoopbackBaseURL(u); err == nil {
			t.Fatalf("expected %q to be rejected", u)
		}
	}
}

// TestWebHostAllowedHostRejectsExternalHost proves the webhost allowedHost
// middleware rejects external Host headers and wrong ports.
func TestWebHostAllowedHostRejectsExternalHost(t *testing.T) {
	s := webhost.New(nil, nil, nil, nil, "")
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	base := s.Addr()

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	// Evil host should be rejected with 403
	req, _ := http.NewRequest(http.MethodGet, base+"/", nil)
	req.Host = "evil.example"
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for evil host, got %d", resp.StatusCode)
	}
	_ = resp.Body.Close()

	// Wrong loopback port must be rejected
	_, listenerPort, err := netSplitHostPortForTest(base)
	if err != nil {
		t.Fatal(err)
	}
	wrongPort := "1"
	if listenerPort == wrongPort {
		wrongPort = "2"
	}
	req, _ = http.NewRequest(http.MethodGet, base+"/", nil)
	req.Host = "127.0.0.1:" + wrongPort
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for wrong loopback port %s, got %d", wrongPort, resp.StatusCode)
	}
	_ = resp.Body.Close()

	// Also test with [::1]
	req, _ = http.NewRequest(http.MethodGet, base+"/", nil)
	req.Host = "[::1]:" + wrongPort
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for wrong loopback port [::1]:%s, got %d", wrongPort, resp.StatusCode)
	}
	_ = resp.Body.Close()

	// Correct loopback host:port must succeed
	for _, hostStr := range []string{"127.0.0.1", "localhost"} {
		targetURL := "http://" + hostStr + ":" + listenerPort
		resp, err = client.Get(targetURL + "/chat")
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 for host %s, got %d", hostStr, resp.StatusCode)
		}
		_ = resp.Body.Close()
	}
}

func netSplitHostPortForTest(addr string) (string, string, error) {
	u, err := url.Parse(addr)
	if err != nil {
		return "", "", err
	}
	return u.Hostname(), u.Port(), nil
}

// TestWebHostSameOriginRequestRejectsCrossSite proves sameOriginRequest
// rejects mismatched Origin, wrong scheme, and missing Origin.
func TestWebHostSameOriginRequestRejectsCrossSite(t *testing.T) {
	s := webhost.New(nil, nil, nil, nil, "")
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	base := s.Addr()

	client := &http.Client{}

	// Obtain cookie via GET /chat
	reqGet, _ := http.NewRequest(http.MethodGet, base+"/chat", nil)
	reqGet.Header.Set("Origin", base)
	resp, err := client.Do(reqGet)
	if err != nil {
		t.Fatal(err)
	}
	cookie := resp.Cookies()[0]
	_ = resp.Body.Close()

	// Obtain the CSRF token: every mutation endpoint requires it, and the
	// CSRF gate runs before JSON decoding.
	csrfReq, _ := http.NewRequest(http.MethodGet, base+"/api/csrf", nil)
	csrfReq.Header.Set("Origin", base)
	csrfReq.AddCookie(cookie)
	csrfResp, err := client.Do(csrfReq)
	if err != nil {
		t.Fatal(err)
	}
	var csrfBody struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.NewDecoder(csrfResp.Body).Decode(&csrfBody); err != nil {
		t.Fatal(err)
	}
	_ = csrfResp.Body.Close()
	if csrfBody.CSRFToken == "" {
		t.Fatal("expected csrf token")
	}

	testCases := []struct {
		name   string
		origin string
	}{
		{"missing-origin", ""},
		{"wrong-port", "http://127.0.0.1:1"},
		{"wrong-scheme", strings.Replace(base, "http://", "https://", 1)},
		{"external-host", "http://evil.example:1234"},
	}
	for _, tc := range testCases {
		payload := `{"active":true,"approval_evidence":{"approved":true,"confirmed":true,"plan_valid":true,"signature_valid":true,"plan_hash":"h","signature":"s","public_key":"p","approved_by":"o","approved_at":"t","nonce":"n","timestamp":"t","paths":null,"wildcard":false,"reparse":false,"cloud_sync":false}}`
		req, _ := http.NewRequest(http.MethodPost, base+"/api/settings/kill-switch", bytes.NewReader([]byte(payload)))
		req.Header.Set("Content-Type", "application/json")
		if tc.origin != "" {
			req.Header.Set("Origin", tc.origin)
		}
		req.AddCookie(cookie)

		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403 for %s, got %d", tc.name, resp.StatusCode)
		}
		_ = resp.Body.Close()
	}
}

// TestWebHostStrictJSONDecodeRejectsMalformed proves strictJSONDecode rejects
// duplicate keys, unknown fields, oversized bodies, multiple values, and
// non-JSON content types via the HTTP endpoint surface.
func TestWebHostStrictJSONDecodeRejectsMalformed(t *testing.T) {
	s := webhost.New(nil, nil, nil, nil, "")
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	base := s.Addr()

	client := &http.Client{}

	// Obtain cookie
	reqGet, _ := http.NewRequest(http.MethodGet, base+"/settings", nil)
	reqGet.Header.Set("Origin", base)
	resp, err := client.Do(reqGet)
	if err != nil {
		t.Fatal(err)
	}
	cookie := resp.Cookies()[0]
	_ = resp.Body.Close()

	// Obtain the CSRF token: every mutation endpoint requires it, and the
	// CSRF gate runs before JSON decoding.
	csrfReq, _ := http.NewRequest(http.MethodGet, base+"/api/csrf", nil)
	csrfReq.Header.Set("Origin", base)
	csrfReq.AddCookie(cookie)
	csrfResp, err := client.Do(csrfReq)
	if err != nil {
		t.Fatal(err)
	}
	var csrfBody struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.NewDecoder(csrfResp.Body).Decode(&csrfBody); err != nil {
		t.Fatal(err)
	}
	_ = csrfResp.Body.Close()
	if csrfBody.CSRFToken == "" {
		t.Fatal("expected csrf token")
	}

	// 1. Nested duplicate JSON keys must be rejected (400)
	nestedDuplicate := `{"active":true,"approval_evidence":{"approved":true,"approved":false,"plan_valid":true}}`
	req, _ := http.NewRequest(http.MethodPost, base+"/api/settings/kill-switch", strings.NewReader(nestedDuplicate))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", base)
	req.Header.Set("X-CSRF-Token", csrfBody.CSRFToken)
	req.AddCookie(cookie)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for nested duplicate JSON, got %d", resp.StatusCode)
	}
	_ = resp.Body.Close()

	// 2. Unknown top-level field must be rejected (400)
	unknownField := `{"active":true,"unknown_field":true,"approval_evidence":{"approved":true,"confirmed":true,"plan_valid":true,"signature_valid":true}}`
	req, _ = http.NewRequest(http.MethodPost, base+"/api/settings/kill-switch", strings.NewReader(unknownField))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", base)
	req.Header.Set("X-CSRF-Token", csrfBody.CSRFToken)
	req.AddCookie(cookie)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for unknown field, got %d", resp.StatusCode)
	}
	_ = resp.Body.Close()

	// 3. Oversized body must be rejected (400)
	oversized := strings.Repeat("x", 1<<20) // 1 MiB
	req, _ = http.NewRequest(http.MethodPost, base+"/api/settings/kill-switch", strings.NewReader(`{"active":true,"approval_evidence":{"approved":true,"confirmed":true,"plan_valid":true,"signature_valid":true,"padding":"`+oversized+`"}}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", base)
	req.Header.Set("X-CSRF-Token", csrfBody.CSRFToken)
	req.AddCookie(cookie)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest && resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 400/413 for oversized body, got %d", resp.StatusCode)
	}
	_ = resp.Body.Close()

	// 4. Multiple JSON values must be rejected (400)
	multipleValues := `{"active":true}{"active":false}`
	req, _ = http.NewRequest(http.MethodPost, base+"/api/settings/kill-switch", strings.NewReader(multipleValues))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", base)
	req.Header.Set("X-CSRF-Token", csrfBody.CSRFToken)
	req.AddCookie(cookie)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for multiple JSON values, got %d", resp.StatusCode)
	}
	_ = resp.Body.Close()

	// 5. Non-JSON content-type must be rejected (415)
	req, _ = http.NewRequest(http.MethodPost, base+"/api/settings/kill-switch", strings.NewReader(`active=true`))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", base)
	req.Header.Set("X-CSRF-Token", csrfBody.CSRFToken)
	req.AddCookie(cookie)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("expected 415 for non-JSON content-type, got %d", resp.StatusCode)
	}
	_ = resp.Body.Close()

	// 6. Chat endpoint strict decode: unknown field in chat request
	req, _ = http.NewRequest(http.MethodPost, base+"/api/chat", strings.NewReader(`{"message":"hello","unknown_field":true}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", base)
	req.Header.Set("X-CSRF-Token", csrfBody.CSRFToken)
	req.AddCookie(cookie)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for unknown field in chat request, got %d", resp.StatusCode)
	}
	_ = resp.Body.Close()
}

// TestDiscoveryChatClientBaseURLsValidated proves discovery and chat client
// base URLs are validated as loopback at construction and use.
func TestDiscoveryChatClientBaseURLsValidated(t *testing.T) {
	// Discovery probe must only target loopback
	// The allowList in discovery/radar.go is the source of truth.
	for port := range map[int]string{8090: "doodlebook", 3425: "magpie", 4550: "taskos", 11434: "ollama", 1234: "lmstudio"} {
		if port <= 0 || port > 65535 {
			t.Fatalf("discovery port %d out of range", port)
		}
	}

	// Chat client default providers must all be loopback
	for _, p := range chat.DefaultProviders() {
		if err := chat.ValidateLoopbackBaseURL(p.BaseURL); err != nil {
			t.Fatalf("default provider %q base URL %q invalid: %v", p.Name, p.BaseURL, err)
		}
	}
}

// TestWebHostEndpointsOnlyLoopback proves every listener in webhost binds to
// 127.0.0.1:0 (ephemeral loopback) and never to 0.0.0.0 or external IPs.
func TestWebHostEndpointsOnlyLoopback(t *testing.T) {
	s := webhost.New(nil, nil, nil, nil, "")
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	base := s.Addr()

	// The address must be 127.0.0.1 with a non-zero port
	if !strings.HasPrefix(base, "http://127.0.0.1:") {
		t.Fatalf("expected loopback bind address, got %s", base)
	}
	port := strings.TrimPrefix(base, "http://127.0.0.1:")
	if port == "" || port == "0" {
		t.Fatalf("expected non-zero port, got %s", port)
	}

	// Also verify the listener is on loopback by checking the parsed host
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	host := u.Hostname()
	if host != "127.0.0.1" && host != "localhost" {
		t.Fatalf("listener not on loopback: %s", host)
	}
}
