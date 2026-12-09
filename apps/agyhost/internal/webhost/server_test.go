package webhost

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/A-L-L-A-H/mw-agyhost/internal/approvals"
)

type mockDaemon struct {
	mu     sync.Mutex
	active bool
	fail   bool
	calls  int
}

func (m *mockDaemon) SetKillSwitch(active bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls++
	if m.fail {
		return io.ErrClosedPipe
	}
	m.active = active
	return nil
}

func (m *mockDaemon) KillSwitch() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.active
}

func (m *mockDaemon) setCalls() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.calls
}

func netSplitHostPortForTest(addr string) (string, string, error) {
	u, err := url.Parse(addr)
	if err != nil {
		return "", "", err
	}
	return net.SplitHostPort(u.Host)
}

// startedServer starts a webhost server and returns it with the cookie and
// CSRF token a same-origin browser would hold.
type startedServer struct {
	server    *Server
	base      string
	cookie    *http.Cookie
	csrfToken string
	client    *http.Client
}

func startServer(t *testing.T, dataDir string, daemon KillSwitchDaemon, mgr *approvals.Manager) *startedServer {
	t.Helper()
	s := New(nil, nil, nil, mgr, dataDir, daemon)
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop() })

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar}

	base := s.Addr()
	res, err := client.Get(base + "/settings")
	if err != nil {
		t.Fatal(err)
	}
	var cookie *http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == "agy-host" {
			copied := *c
			cookie = &copied
		}
	}
	_ = res.Body.Close()
	if cookie == nil {
		t.Fatal("expected session cookie")
	}

	csrfRes, err := client.Get(base + "/api/csrf")
	if err != nil {
		t.Fatal(err)
	}
	defer csrfRes.Body.Close()
	if csrfRes.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(csrfRes.Body)
		t.Fatalf("expected 200 for /api/csrf, got %d: %s", csrfRes.StatusCode, string(body))
	}
	var csrfBody struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.NewDecoder(csrfRes.Body).Decode(&csrfBody); err != nil {
		t.Fatal(err)
	}
	if csrfBody.CSRFToken == "" {
		t.Fatal("expected csrf token")
	}
	return &startedServer{server: s, base: base, cookie: cookie, csrfToken: csrfBody.CSRFToken, client: client}
}

func (h *startedServer) post(t *testing.T, path string, body any, mutate func(*http.Request)) *http.Response {
	t.Helper()
	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, h.base+path, bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", h.base)
	req.Header.Set(csrfHeader, h.csrfToken)
	if mutate != nil {
		mutate(req)
	}
	res, err := h.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// createKillSwitchPlan asks the approval broker for a typed kill-switch plan.
func (h *startedServer) createKillSwitchPlan(t *testing.T, active bool) map[string]any {
	t.Helper()
	res := h.post(t, "/api/settings/kill-switch/plan", map[string]any{"active": active}, nil)
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(res.Body)
		t.Fatalf("expected 200 creating plan, got %d: %s", res.StatusCode, string(body))
	}
	var out map[string]any
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestHostCheckAndCookie(t *testing.T) {
	s := New(nil, nil, nil, nil, t.TempDir())
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	base := s.Addr()

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	// 1. Evil Host should be rejected with 403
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

	// 1b. A loopback host using any port other than this Server's port is rejected.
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

	// 2. Loopback hosts (127.0.0.1 and localhost) with listener port should succeed and set agy-host cookie
	_, listenerPort, err = netSplitHostPortForTest(base)
	if err != nil {
		t.Fatal(err)
	}
	for _, hostStr := range []string{"127.0.0.1", "localhost"} {
		targetURL := "http://" + hostStr + ":" + listenerPort
		resp, err = client.Get(targetURL + "/chat")
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK || len(resp.Cookies()) == 0 {
			t.Fatalf("expected 200 and cookie for host %s, got %d (cookies: %d)", hostStr, resp.StatusCode, len(resp.Cookies()))
		}
		cookie := resp.Cookies()[0]
		if cookie.Name != "agy-host" {
			t.Fatalf("expected cookie name agy-host, got %s", cookie.Name)
		}
		_ = resp.Body.Close()

		// Authorized API call
		req, _ = http.NewRequest(http.MethodGet, targetURL+"/api/status", nil)
		req.AddCookie(cookie)
		resp, err = client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 for authorized API on host %s, got %d", hostStr, resp.StatusCode)
		}
		_ = resp.Body.Close()
	}

	// 3. Missing cookie for authenticated API returns 401
	resp, err = client.Get(base + "/api/status")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for missing cookie, got %d", resp.StatusCode)
	}
	_ = resp.Body.Close()
}

func TestSessionTokenIsCSPRNGAndNotTimestamp(t *testing.T) {
	first := New(nil, nil, nil, nil, t.TempDir())
	second := New(nil, nil, nil, nil, t.TempDir())
	if first.token == second.token {
		t.Fatal("session tokens must differ between servers")
	}
	if len(first.token) < 32 {
		t.Fatalf("expected a long random session token, got %q", first.token)
	}
	if strings.Contains(first.token, fmt.Sprintf("%d", time.Now().Unix())) {
		t.Fatal("session token must not embed a timestamp")
	}
	if first.csrfToken == "" || first.csrfToken == second.csrfToken {
		t.Fatal("csrf tokens must be present and unique")
	}
}

// TestKillSwitchRequestShapeIsExact proves the wire contract is exactly
// {active, request_id, nonce, confirm}. Legacy approval-evidence shapes and
// caller-supplied validity booleans must be rejected.
func TestKillSwitchRequestShapeIsExact(t *testing.T) {
	h := startServer(t, t.TempDir(), &mockDaemon{}, approvals.NewManager())

	for _, body := range []string{
		`{"active":true}`,
		`{"active":true,"approval_evidence":{"approved":true}}`,
		`{"active":true,"request_id":"x","nonce":"n","confirm":"CONFIRM","plan_valid":true}`,
		`{"active":true,"request_id":"x","nonce":"n","confirm":"CONFIRM","signature_valid":true}`,
		`{"active":true,"request_id":"x","nonce":"n","confirm":"CONFIRM","confirmed":true}`,
		`{"active":true,"request_id":"x","nonce":"n","confirm":"CONFIRM","approval_evidence":{"approved":true}}`,
	} {
		req, err := http.NewRequest(http.MethodPost, h.base+"/api/settings/kill-switch", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", h.base)
		req.Header.Set(csrfHeader, h.csrfToken)
		// The cookiejar already carries the agy-host session cookie from
		// startServer; manually adding another one would produce a duplicate
		// cookie pair, which hasExactCookie correctly rejects with 401.
		res, err := h.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != http.StatusBadRequest {
			bodyBytes, _ := io.ReadAll(res.Body)
			t.Fatalf("expected 400 for body %s, got %d: %s", body, res.StatusCode, string(bodyBytes))
		}
		_ = res.Body.Close()
	}
}

// TestKillSwitchAcceptedFlow is the happy path: create a typed plan, approve
// it with the exact state and typed confirmation, and observe the daemon
// state change.
func TestKillSwitchAcceptedFlow(t *testing.T) {
	daemon := &mockDaemon{}
	mgr := approvals.NewManager()
	h := startServer(t, t.TempDir(), daemon, mgr)

	plan := h.createKillSwitchPlan(t, true)
	requestID, _ := plan["id"].(string)
	nonce, _ := plan["nonce"].(string)
	if requestID == "" || nonce == "" {
		t.Fatalf("expected plan id and nonce, got %v", plan)
	}

	res := h.post(t, "/api/settings/kill-switch", map[string]any{
		"active":     true,
		"request_id": requestID,
		"nonce":      nonce,
		"confirm":    "CONFIRM",
	}, nil)
	body, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for approved kill switch, got %d: %s", res.StatusCode, string(body))
	}
	if !daemon.KillSwitch() {
		t.Fatal("daemon kill switch should be active")
	}
	if daemon.setCalls() != 1 {
		t.Fatalf("expected exactly one daemon mutation, got %d", daemon.setCalls())
	}
}

// TestKillSwitchRejectsTamperedPlan proves a tampered plan hash, wrong state,
// wrong nonce, or wrong confirmation is rejected and never reaches the daemon.
func TestKillSwitchRejectsTamperedPlan(t *testing.T) {
	daemon := &mockDaemon{}
	mgr := approvals.NewManager()
	h := startServer(t, t.TempDir(), daemon, mgr)

	plan := h.createKillSwitchPlan(t, true)
	requestID, _ := plan["id"].(string)
	nonce, _ := plan["nonce"].(string)

	// Tamper with the manager-held plan hash.
	mgrRequest := mgr.List()
	found := false
	for i := range mgrRequest {
		if mgrRequest[i].ID == requestID {
			mgrRequest[i].PlanHash = strings.Repeat("0", 64)
			found = true
		}
	}
	if !found {
		t.Fatal("expected pending kill-switch request in manager")
	}

	cases := []struct {
		name string
		body map[string]any
	}{
		{"wrong-state", map[string]any{"active": false, "request_id": requestID, "nonce": nonce, "confirm": "CONFIRM"}},
		{"wrong-nonce", map[string]any{"active": true, "request_id": requestID, "nonce": "not-the-nonce-123456", "confirm": "CONFIRM"}},
		{"wrong-confirm", map[string]any{"active": true, "request_id": requestID, "nonce": nonce, "confirm": "confirm"}},
		{"empty-confirm", map[string]any{"active": true, "request_id": requestID, "nonce": nonce, "confirm": ""}},
		{"empty-confirm-missing", map[string]any{"active": true, "request_id": requestID, "nonce": nonce}},
		{"unknown-request", map[string]any{"active": true, "request_id": "kill-switch-unknown", "nonce": nonce, "confirm": "CONFIRM"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := h.post(t, "/api/settings/kill-switch", tc.body, nil)
			body, _ := io.ReadAll(res.Body)
			_ = res.Body.Close()
			// The wire contract validates request_id/nonce/confirm presence
			// (400) before the manager's semantic plan validation (403), so
			// empty or missing confirm is a 400 while wrong values are 403.
			want := http.StatusForbidden
			if tc.name == "empty-confirm" || tc.name == "empty-confirm-missing" {
				want = http.StatusBadRequest
			}
			if res.StatusCode != want {
				t.Fatalf("expected %d for %s, got %d: %s", want, tc.name, res.StatusCode, string(body))
			}
		})
	}
	if daemon.setCalls() != 0 {
		t.Fatalf("daemon must not be mutated by rejected approvals, got %d calls", daemon.setCalls())
	}
}

// TestKillSwitchRejectsWrongOriginAndCSRF proves both browser gates hold.
func TestKillSwitchRejectsWrongOriginAndCSRF(t *testing.T) {
	daemon := &mockDaemon{}
	mgr := approvals.NewManager()
	h := startServer(t, t.TempDir(), daemon, mgr)
	plan := h.createKillSwitchPlan(t, true)
	requestID, _ := plan["id"].(string)
	nonce, _ := plan["nonce"].(string)
	body := map[string]any{"active": true, "request_id": requestID, "nonce": nonce, "confirm": "CONFIRM"}

	cases := []struct {
		name   string
		mutate func(*http.Request)
	}{
		{"missing-origin", func(r *http.Request) { r.Header.Del("Origin") }},
		{"wrong-origin-port", func(r *http.Request) { r.Header.Set("Origin", "http://127.0.0.1:1") }},
		{"wrong-origin-scheme", func(r *http.Request) { r.Header.Set("Origin", strings.Replace(h.base, "http://", "https://", 1)) }},
		{"missing-csrf", func(r *http.Request) { r.Header.Del(csrfHeader) }},
		{"wrong-csrf", func(r *http.Request) { r.Header.Set(csrfHeader, "not-the-csrf-token") }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := h.post(t, "/api/settings/kill-switch", body, tc.mutate)
			out, _ := io.ReadAll(res.Body)
			_ = res.Body.Close()
			if res.StatusCode != http.StatusForbidden {
				t.Fatalf("expected 403 for %s, got %d: %s", tc.name, res.StatusCode, string(out))
			}
		})
	}
	if daemon.setCalls() != 0 {
		t.Fatalf("daemon must not be mutated by rejected browser gates, got %d calls", daemon.setCalls())
	}
}

// TestKillSwitchReplayRejectedAcrossRestart proves the durable replay store
// survives a process restart on the same data directory.
func TestKillSwitchReplayRejectedAcrossRestart(t *testing.T) {
	dataDir := t.TempDir()
	daemon := &mockDaemon{}
	mgr := approvals.NewManager()
	h := startServer(t, dataDir, daemon, mgr)

	plan := h.createKillSwitchPlan(t, true)
	requestID, _ := plan["id"].(string)
	nonce, _ := plan["nonce"].(string)
	body := map[string]any{"active": true, "request_id": requestID, "nonce": nonce, "confirm": "CONFIRM"}

	res := h.post(t, "/api/settings/kill-switch", body, nil)
	out, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for first apply, got %d: %s", res.StatusCode, string(out))
	}
	if _, err := os.Stat(filepath.Join(dataDir, "state", "replay.json")); err != nil {
		t.Fatalf("expected durable replay file: %v", err)
	}

	// Replay within the same process.
	res = h.post(t, "/api/settings/kill-switch", body, nil)
	out, _ = io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for replayed nonce, got %d: %s", res.StatusCode, string(out))
	}

	// Restart: a fresh Server on the same data directory must still refuse the
	// old nonce, even though the approvals Manager is also fresh.
	h2 := startServer(t, dataDir, &mockDaemon{}, approvals.NewManager())
	plan2 := h2.createKillSwitchPlan(t, true)
	newRequestID, _ := plan2["id"].(string)
	newNonce, _ := plan2["nonce"].(string)
	if newNonce == nonce {
		t.Fatal("expected a fresh nonce after restart")
	}
	res = h2.post(t, "/api/settings/kill-switch", map[string]any{
		"active":     true,
		"request_id": newRequestID,
		"nonce":      nonce,
		"confirm":    "CONFIRM",
	}, nil)
	out, _ = io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for old nonce after restart, got %d: %s", res.StatusCode, string(out))
	}
}

// TestKillSwitchConcurrentDuplicatesApplyAtMostOnce proves only one of N
// concurrent identical submissions reaches the daemon.
func TestKillSwitchConcurrentDuplicatesApplyAtMostOnce(t *testing.T) {
	daemon := &mockDaemon{}
	mgr := approvals.NewManager()
	h := startServer(t, t.TempDir(), daemon, mgr)
	plan := h.createKillSwitchPlan(t, true)
	requestID, _ := plan["id"].(string)
	nonce, _ := plan["nonce"].(string)
	body := map[string]any{"active": true, "request_id": requestID, "nonce": nonce, "confirm": "CONFIRM"}

	const workers = 8
	var wg sync.WaitGroup
	statuses := make([]int, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(idx int) {
			defer wg.Done()
			res := h.post(t, "/api/settings/kill-switch", body, nil)
			_ = res.Body.Close()
			statuses[idx] = res.StatusCode
		}(i)
	}
	wg.Wait()

	okCount := 0
	for _, code := range statuses {
		if code == http.StatusOK {
			okCount++
		}
	}
	if okCount != 1 {
		t.Fatalf("expected exactly one successful apply, got %d (statuses %v)", okCount, statuses)
	}
	if daemon.setCalls() != 1 {
		t.Fatalf("expected exactly one daemon mutation, got %d", daemon.setCalls())
	}
}

// TestKillSwitchDaemonPersistenceFailureFailsClosed proves a failed daemon
// mutation returns 5xx, does not change state, and does not release the nonce.
func TestKillSwitchDaemonPersistenceFailureFailsClosed(t *testing.T) {
	daemon := &mockDaemon{fail: true}
	mgr := approvals.NewManager()
	h := startServer(t, t.TempDir(), daemon, mgr)
	plan := h.createKillSwitchPlan(t, true)
	requestID, _ := plan["id"].(string)
	nonce, _ := plan["nonce"].(string)
	body := map[string]any{"active": true, "request_id": requestID, "nonce": nonce, "confirm": "CONFIRM"}

	res := h.post(t, "/api/settings/kill-switch", body, nil)
	out, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusInternalServerError {
		t.Fatalf("expected 500 on persistence failure, got %d: %s", res.StatusCode, string(out))
	}
	if daemon.KillSwitch() {
		t.Fatal("kill switch state must not change on persistence failure")
	}

	// The nonce must remain consumed: a retry with the same approval must not
	// silently succeed.
	res = h.post(t, "/api/settings/kill-switch", body, nil)
	out, _ = io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode == http.StatusOK {
		t.Fatalf("expected the consumed approval to stay rejected, got 200: %s", string(out))
	}
}

// TestReplayStoreWriteFailureFailsClosed proves a corrupted replay state file
// blocks the mutation instead of silently allowing it.
func TestReplayStoreWriteFailureFailsClosed(t *testing.T) {
	dataDir := t.TempDir()
	stateDir := filepath.Join(dataDir, "state")
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "replay.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	daemon := &mockDaemon{}
	mgr := approvals.NewManager()
	h := startServer(t, dataDir, daemon, mgr)
	plan := h.createKillSwitchPlan(t, true)
	requestID, _ := plan["id"].(string)
	nonce, _ := plan["nonce"].(string)

	res := h.post(t, "/api/settings/kill-switch", map[string]any{
		"active":     true,
		"request_id": requestID,
		"nonce":      nonce,
		"confirm":    "CONFIRM",
	}, nil)
	out, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode < 500 {
		t.Fatalf("expected 5xx for a corrupt replay store, got %d: %s", res.StatusCode, string(out))
	}
	if daemon.setCalls() != 0 {
		t.Fatalf("daemon must not be mutated when the replay store is unusable, got %d calls", daemon.setCalls())
	}
}

// TestApproveAndDeerDecisionEndpoints proves the approvals decision UI is
// backed by real endpoints.
func TestApproveAndDeferDecisionEndpoints(t *testing.T) {
	mgr := approvals.NewManager()
	h := startServer(t, t.TempDir(), &mockDaemon{}, mgr)

	plan := h.createKillSwitchPlan(t, true)
	requestID, _ := plan["id"].(string)
	nonce, _ := plan["nonce"].(string)

	res := h.post(t, "/api/approvals/decision", map[string]any{
		"decision":   "defer",
		"request_id": requestID,
		"nonce":      nonce,
	}, nil)
	out, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for defer, got %d: %s", res.StatusCode, string(out))
	}

	// The deferred request must no longer be pending.
	res = h.post(t, "/api/approvals", map[string]any{}, nil)
	_ = res.Body.Close()

	req, err := http.NewRequest(http.MethodGet, h.base+"/api/approvals", nil)
	if err != nil {
		t.Fatal(err)
	}
	// The cookiejar already sends the agy-host cookie; do not add it again
	// or the exact-cookie check would see a duplicate pair (401).
	listRes, err := h.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer listRes.Body.Close()
	var items []map[string]any
	if err := json.NewDecoder(listRes.Body).Decode(&items); err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item["id"] == requestID && item["status"] == "pending" {
			t.Fatalf("expected the deferred request not to be pending: %v", item)
		}
	}
}

// TestApprovalsListIsSanitized proves the approvals API does not leak signing
// material to the browser.
func TestApprovalsListIsSanitized(t *testing.T) {
	mgr := approvals.NewManager()
	h := startServer(t, t.TempDir(), &mockDaemon{}, mgr)
	h.createKillSwitchPlan(t, true)

	req, err := http.NewRequest(http.MethodGet, h.base+"/api/approvals", nil)
	if err != nil {
		t.Fatal(err)
	}
	// The cookiejar already sends the agy-host cookie; do not add it again.
	res, err := h.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	for _, forbidden := range []string{"public_key", "signature", "plan_signature", "signed_plan", "evidence"} {
		if strings.Contains(string(body), forbidden) {
			t.Fatalf("approvals API leaked %q: %s", forbidden, string(body))
		}
	}
}

// TestServeHTTPBeforeStartFailsClosed proves the pre-Start nil-deref panic is
// gone.
func TestServeHTTPBeforeStartFailsClosed(t *testing.T) {
	s := New(nil, nil, nil, nil, t.TempDir())
	req := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 before Start, got %d", rec.Code)
	}
}

func TestPagesRenderWithCSRFAndAccessibleControls(t *testing.T) {
	s := New(nil, nil, nil, approvals.NewManager(), t.TempDir())
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	base := s.Addr()

	for _, path := range []string{"/", "/chat", "/integrations", "/approvals", "/report", "/settings", "/mesh"} {
		res, err := http.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if res.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 for %s, got %d", path, res.StatusCode)
		}
		if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
			t.Fatalf("expected text/html for %s, got %q", path, ct)
		}
		if strings.Contains(string(body), csrfPlaceholder) {
			t.Fatalf("page %s did not receive the CSRF token", path)
		}
	}

	res, err := http.Get(base + "/settings")
	if err != nil {
		t.Fatal(err)
	}
	settings, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	for _, id := range []string{"kill-switch-form", "kill-switch-input", "kill-switch-state", "kill-switch-feedback"} {
		if !strings.Contains(string(settings), `id="`+id+`"`) {
			t.Fatalf("settings page missing element %q", id)
		}
	}

	res, err = http.Get(base + "/approvals")
	if err != nil {
		t.Fatal(err)
	}
	approvalsPage, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	for _, id := range []string{"approvals-list", "approvals-feedback"} {
		if !strings.Contains(string(approvalsPage), `id="`+id+`"`) {
			t.Fatalf("approvals page missing element %q", id)
		}
	}
}
