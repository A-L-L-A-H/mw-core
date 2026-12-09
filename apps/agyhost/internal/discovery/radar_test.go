package discovery

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/A-L-L-A-H/mw-agyhost/internal/config"
)

func TestRadarLoadSave(t *testing.T) {
	dir := t.TempDir()
	r := NewRadar(dir)
	if err := r.Load(); err != nil {
		t.Fatal(err)
	}
	if len(r.state.Services) != 0 {
		t.Fatal("expected empty services")
	}
	if r.state.SchemaVersion == "" {
		t.Fatal("expected schema version")
	}
	if r.state.GeneratedAt == "" {
		t.Fatal("expected generated at")
	}
	if r.state.PolicySnapshot == "" {
		t.Fatal("expected policy snapshot")
	}
	if r.state.Ports == nil || r.state.Processes == nil || r.state.Files == nil ||
		r.state.StartupEntries == nil || r.state.Warnings == nil {
		t.Fatal("expected non-nil collections")
	}
	r.state.Services = Services{{Name: "test", Port: 1234}}
	r.state.Ports = []int{1234}
	r.state.Processes = []ProcessInfo{{PID: 42, Name: "test", Port: 1234}}
	r.state.Files = []FileInfo{{Path: "x", Exists: true}}
	r.state.StartupEntries = []StartupInfo{{Name: "run", Command: "cmd", Source: "HKCU"}}
	if err := r.Save(); err != nil {
		t.Fatal(err)
	}
	r2 := NewRadar(dir)
	if err := r2.Load(); err != nil {
		t.Fatal(err)
	}
	if len(r2.state.Services) != 1 || r2.state.Services[0].Name != "test" {
		t.Fatal("state not persisted")
	}
	if len(r2.state.Ports) != 1 || r2.state.Ports[0] != 1234 {
		t.Fatal("ports not persisted")
	}
	if len(r2.state.Processes) != 1 || r2.state.Processes[0].PID != 42 {
		t.Fatal("processes not persisted")
	}
	if len(r2.state.Files) != 1 || !r2.state.Files[0].Exists {
		t.Fatal("files not persisted")
	}
	if len(r2.state.StartupEntries) != 1 {
		t.Fatal("startup entries not persisted")
	}
	if r2.state.SchemaVersion != currentSchemaVersion {
		t.Fatalf("unexpected schema version %q", r2.state.SchemaVersion)
	}
	if r2.state.PolicySnapshot != "default" {
		t.Fatalf("unexpected policy snapshot %q", r2.state.PolicySnapshot)
	}
}

func TestRadarSaveIsAtomic(t *testing.T) {
	dir := t.TempDir()
	r := NewRadar(dir)
	r.state = emptyDiscoveryState()
	r.state.Services = Services{{Name: "magpie", Port: 3425}}
	if err := r.Save(); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(dir, "state"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("temporary file left behind: %s", e.Name())
		}
	}
}

func TestRadarLoadBackfillsMissingFields(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "state"), 0o700); err != nil {
		t.Fatal(err)
	}
	raw := `{"services":[{"name":"magpie","port":3425}]}`
	if err := os.WriteFile(filepath.Join(dir, "state", discoveryFileName), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	r := NewRadar(dir)
	if err := r.Load(); err != nil {
		t.Fatal(err)
	}
	if r.state.SchemaVersion != currentSchemaVersion {
		t.Fatal("expected backfilled schema version")
	}
	if r.state.GeneratedAt == "" || r.state.PolicySnapshot == "" {
		t.Fatal("expected backfilled metadata")
	}
	if r.state.Ports == nil || r.state.Processes == nil || r.state.Files == nil || r.state.StartupEntries == nil {
		t.Fatal("expected backfilled collections")
	}
	if len(r.state.Services) != 1 || r.state.Services[0].Name != "magpie" {
		t.Fatal("expected legacy services to load")
	}
}

func TestServicesJSONIsObject(t *testing.T) {
	services := Services{{Name: "magpie", Port: 3425}, {Name: "taskos", Port: 4550}}
	b, err := json.Marshal(services)
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]ServiceInfo
	if err := json.Unmarshal(b, &obj); err != nil {
		t.Fatal(err)
	}
	if obj["magpie"].Port != 3425 || obj["taskos"].Port != 4550 {
		t.Fatalf("unexpected services json %s", b)
	}
}

func TestRadarStopIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	r := NewRadar(dir)
	r.Stop()
	r.Stop()
	r.Stop()
}

func TestRadarStopAfterStartIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	r := NewRadar(dir)
	r.Start(context.Background(), config.DiscoveryConfig{Enabled: true, Interval: "1h"})
	r.Stop()
	r.Stop()
}

func TestRadarScanOnceKeepsPreviousStateUntilReplacementReady(t *testing.T) {
	dir := t.TempDir()
	r := NewRadar(dir)
	r.state = emptyDiscoveryState()
	r.state.LastScan = "previous-scan"
	r.state.Services = Services{{Name: "sentinel", Port: 4242}}
	r.state.Ports = []int{4242}

	done := make(chan struct{})
	go func() {
		r.scanOnce()
		close(done)
	}()

	// A scan in progress must never publish a half-built snapshot. Every
	// snapshot observed from here on is either the untouched previous state
	// (previous scan marker WITH the sentinel service) or a complete
	// replacement (new scan marker with ports). Mixing the two, or exposing
	// an empty state, fails: that is the property scanOnce's swap protects.
	observed := 0
	for {
		mid := r.GetState()
		observed++
		if mid.LastScan == "" || mid.GeneratedAt == "" || len(mid.Ports) == 0 {
			t.Fatalf("incomplete snapshot published during scan: %+v", mid)
		}
		if mid.LastScan == "previous-scan" {
			if len(mid.Services) != 1 || mid.Services[0].Name != "sentinel" || mid.Ports[0] != 4242 {
				t.Fatalf("previous snapshot partially replaced: %+v", mid)
			}
		}
		select {
		case <-done:
			if observed == 0 {
				t.Fatal("no snapshot observed")
			}
			final := r.GetState()
			if final.LastScan == "" || final.LastScan == "previous-scan" || len(final.Ports) == 0 {
				t.Fatalf("scan did not publish a complete replacement: %+v", final)
			}
			return
		case <-time.After(time.Millisecond):
		}
	}
}

func TestRadarScanOnceDoesNotPanic(t *testing.T) {
	dir := t.TempDir()
	r := NewRadar(dir)
	r.scanOnce()
	state := r.GetState()
	if state.LastScan == "" {
		t.Fatal("last_scan not set")
	}
	if state.GeneratedAt == "" {
		t.Fatal("generated_at not set")
	}
	if state.SchemaVersion != currentSchemaVersion {
		t.Fatal("schema_version not set")
	}
	if len(state.Ports) == 0 {
		t.Fatal("expected allowlisted ports")
	}
}

func TestDiscoveryProbeJSONRejectsMalformedState(t *testing.T) {
	for _, raw := range [][]byte{nil, []byte(`{"services":`), []byte(`[]`), []byte(`{"services":[{"port":"bad"}]}`)} {
		var state DiscoveryState
		if err := json.Unmarshal(raw, &state); err == nil && raw != nil {
			// JSON arrays and type mismatches are expected to be rejected where incompatible.
			if len(raw) > 0 && string(raw) == `[]` {
				t.Fatal("discovery state array should not decode as an object")
			}
		}
	}
}

func FuzzDiscoveryProbeJSON(f *testing.F) {
	f.Add([]byte(`{"last_scan":"2026-12-04T00:00:00Z","services":[{"name":"magpie","port":3425}],"warnings":[]}`))
	f.Add([]byte(`{}`))
	f.Add([]byte(`[]`))
	f.Add([]byte(`{"services":[{"port":"bad"}]}`))
	f.Add([]byte(`null`))

	f.Fuzz(func(t *testing.T, raw []byte) {
		var state DiscoveryState
		_ = json.Unmarshal(raw, &state)
	})
}

// loopbackPort extracts the ephemeral loopback port of a test server so the
// radar's strictly loopback-only probes can be exercised without touching a
// fixed host port.
func loopbackPort(t *testing.T, raw string) int {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse test server url %q: %v", raw, err)
	}
	if host := u.Hostname(); net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
		t.Fatalf("test server %q is not loopback", raw)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("test server %q has no port: %v", raw, err)
	}
	return port
}

func serveJSON(t *testing.T, routes map[string]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := routes[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestDiscoveryStateJSONHasRequiredFields(t *testing.T) {
	state := emptyDiscoveryState()
	state.Services = Services{{Name: "magpie", Port: magpiePort, Identity: "magpie", ModelsCount: 1432}}
	state.Warnings = []string{"w"}
	b, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{
		"schema_version", "generated_at", "policy_snapshot", "ports",
		"processes", "files", "startup_entries", "services", "warnings",
	} {
		if _, ok := decoded[key]; !ok {
			t.Fatalf("discovery state JSON is missing %q: %s", key, b)
		}
	}
	var services map[string]ServiceInfo
	if err := json.Unmarshal(decoded["services"], &services); err != nil {
		t.Fatalf("services must be an object: %v", err)
	}
	if services["magpie"].ModelsCount != 1432 {
		t.Fatalf("models_count not persisted: %s", decoded["services"])
	}
}

func TestBuildWarningsMagpieNonLoopbackAndTaskOSHKCRun(t *testing.T) {
	warnings := buildWarnings(warningSignals{
		MagpieNonLoopbackBind: "172.31.240.1:3425",
		TaskOSHKCURun:         true,
		TaskOSScheduledTask:   false,
	})
	joined := strings.Join(warnings, "\n")
	if !strings.Contains(joined, "Magpie non-loopback binding detected at 172.31.240.1:3425") {
		t.Fatalf("missing Magpie non-loopback warning: %v", warnings)
	}
	if !strings.Contains(joined, "HKCU Run entry") || !strings.Contains(joined, "without a matching scheduled task") {
		t.Fatalf("missing TaskOS HKCU warning: %v", warnings)
	}
}

func TestBuildWarningsCleanHostIsSilent(t *testing.T) {
	if warnings := buildWarnings(warningSignals{}); len(warnings) != 0 {
		t.Fatalf("expected no warnings for a clean host, got %v", warnings)
	}
	verified := warningSignals{
		TaskOSHKCURun:       true,
		TaskOSScheduledTask: true,
		MagpieIdentity:      "magpie",
		TaskOSIdentity:      "plan-taskos-observatory",
		TaskOSDetected:      true,
		Services: []ServiceInfo{{
			Name: "magpie", Port: magpiePort, PID: 42, Owner: `HOST\user`, Signed: true,
		}},
	}
	if warnings := buildWarnings(verified); len(warnings) != 0 {
		t.Fatalf("expected no warnings for a fully verified host, got %v", warnings)
	}
}

func TestBuildWarningsTaskOSStalePIDAndPortMismatch(t *testing.T) {
	warnings := buildWarnings(warningSignals{
		TaskOSPIDFile:  true,
		TaskOSPIDPort:  4558,
		TaskOSDetected: false,
	})
	joined := strings.Join(warnings, "\n")
	if !strings.Contains(joined, "records port 4558") || !strings.Contains(joined, fmt.Sprintf("allowlisted port is %d", taskosPort)) {
		t.Fatalf("missing port-mismatch warning: %v", warnings)
	}
	if !strings.Contains(joined, "stale") || !strings.Contains(joined, fmt.Sprintf("127.0.0.1:%d", taskosPort)) {
		t.Fatalf("missing stale pid warning: %v", warnings)
	}
	if warnings := buildWarnings(warningSignals{TaskOSPIDFile: true, TaskOSPIDPort: taskosPort, TaskOSDetected: true}); len(warnings) != 0 {
		t.Fatalf("expected no warning when the pid file matches a live service, got %v", warnings)
	}
}

func TestBuildWarningsIdentityMismatch(t *testing.T) {
	warnings := buildWarnings(warningSignals{
		MagpieIdentity: "impostor",
		TaskOSIdentity: "not-taskos",
	})
	joined := strings.Join(warnings, "\n")
	if !strings.Contains(joined, `identifies itself as "impostor", not magpie`) {
		t.Fatalf("missing Magpie identity warning: %v", warnings)
	}
	if !strings.Contains(joined, `identifies itself as "not-taskos", not plan-taskos`) {
		t.Fatalf("missing TaskOS identity warning: %v", warnings)
	}
}

func TestBuildWarningsUnverifiedProcessIdentity(t *testing.T) {
	warnings := buildWarnings(warningSignals{Services: []ServiceInfo{
		{Name: "magpie", Port: magpiePort, PID: 0, Owner: "", Signed: false, ExePath: `Z:\magpie\magpie.exe`},
	}})
	joined := strings.Join(warnings, "\n")
	if !strings.Contains(joined, "owning process could not be verified") {
		t.Fatalf("missing owner warning: %v", warnings)
	}
	if !strings.Contains(joined, "not Authenticode-verified") || !strings.Contains(joined, `Z:\magpie\magpie.exe`) {
		t.Fatalf("missing signature warning: %v", warnings)
	}
}

func TestProbePortMagpieHandshakeLiveShape(t *testing.T) {
	// Shapes taken from a live Magpie: models is a count, mcp_hub is a boolean,
	// and /v1/magpie/mcp answers with a servers array.
	srv := serveJSON(t, map[string]string{
		"/": `{"apis":["/v1/chat/completions","/v1/responses","/v1/messages","/mcp/magpie/hub"],` +
			`"mcp_hub":true,"models":1432,"name":"magpie","pid":7572,"version":"0.1.5866"}`,
		"/v1/models":     `{"data":[{"id":"group/fs"},{"id":"group/never-stuck"},{"id":"auto/gemini-flash-latest"}]}`,
		"/v1/magpie/mcp": `{"servers":[{"name":"magpie-web-search","path":"/mcp/magpie/web-search"},{"name":"magpie-vision","path":"/mcp/magpie/vision"}]}`,
	})
	port := loopbackPort(t, srv.URL)

	info, ok := probePort(port, "magpie")
	if !ok {
		t.Fatal("expected Magpie listener to be detected")
	}
	if info.Identity != "magpie" {
		t.Fatalf("identity not captured: %q", info.Identity)
	}
	if info.Version != "0.1.5866" {
		t.Fatalf("version not captured: %q", info.Version)
	}
	if info.PID != 7572 {
		t.Fatalf("pid not captured: %d", info.PID)
	}
	if info.ModelsCount != 3 {
		t.Fatalf("expected catalogue count 3, got %d", info.ModelsCount)
	}
	if len(info.Models) != 3 || info.Models[0] != "group/fs" {
		t.Fatalf("models not captured: %v", info.Models)
	}
	if info.MCPHub != "/mcp/magpie/hub" {
		t.Fatalf("mcp hub not normalized from boolean flag: %q", info.MCPHub)
	}
	if len(info.MCPServers) != 2 || info.MCPServers[0] != "magpie-web-search" {
		t.Fatalf("mcp servers not captured: %v", info.MCPServers)
	}
	if len(info.APIs) != 4 {
		t.Fatalf("apis not captured: %v", info.APIs)
	}
}

func TestProbePortMagpieToleratesCountOnlyCatalogue(t *testing.T) {
	srv := serveJSON(t, map[string]string{
		"/": `{"mcp_hub":false,"models":1432,"name":"magpie","pid":1,"version":"9.9.9"}`,
	})
	info, ok := probePort(loopbackPort(t, srv.URL), "magpie")
	if !ok {
		t.Fatal("expected listener")
	}
	if info.Version != "9.9.9" || info.ModelsCount != 1432 {
		t.Fatalf("count-only root not decoded: %+v", info)
	}
	if len(info.Models) != 0 {
		t.Fatalf("no catalogue should be invented: %v", info.Models)
	}
	if info.MCPHub != "" {
		t.Fatalf("expected no hub for mcp_hub=false: %q", info.MCPHub)
	}
}

func TestProbePortMagpieCapsCatalogue(t *testing.T) {
	ids := make([]string, 0, maxDiscoveryModels+50)
	for i := 0; i < maxDiscoveryModels+50; i++ {
		ids = append(ids, fmt.Sprintf(`{"id":"model-%d"}`, i))
	}
	srv := serveJSON(t, map[string]string{
		"/v1/models": `{"data":[` + strings.Join(ids, ",") + `]}`,
	})
	info, ok := probePort(loopbackPort(t, srv.URL), "magpie")
	if !ok {
		t.Fatal("expected listener")
	}
	if len(info.Models) != maxDiscoveryModels {
		t.Fatalf("expected catalogue capped at %d, got %d", maxDiscoveryModels, len(info.Models))
	}
	if info.ModelsCount != maxDiscoveryModels+50 {
		t.Fatalf("expected true total %d, got %d", maxDiscoveryModels+50, info.ModelsCount)
	}
}

func TestProbePortTaskOSHandshakeFiltersMutationEndpoints(t *testing.T) {
	srv := serveJSON(t, map[string]string{
		"/healthz": `{"service":"plan-taskos-observatory","status":"ok","version":"1.3.0"}`,
		"/.well-known/mw-capabilities": `{"capabilities":["read-only","proofs"],"endpoints":[` +
			`"/healthz","/api/snapshot","/api/automation/status","/api/claims","POST /api/execute","/v1/sync/push"]}`,
	})
	info, ok := probePort(loopbackPort(t, srv.URL), "taskos")
	if !ok {
		t.Fatal("expected TaskOS listener")
	}
	if info.Identity != "plan-taskos-observatory" || info.Version != "1.3.0" {
		t.Fatalf("identity/version not captured: %+v", info)
	}
	if !taskosReadOnlyEndpoint("/api/automation/status") {
		t.Fatal("automation status must be allowlisted")
	}
	joined := strings.Join(info.Endpoints, "|")
	for _, mutation := range []string{"/api/execute", "/api/claims", "/v1/sync/push"} {
		if strings.Contains(joined, mutation) {
			t.Fatalf("mutation endpoint %q advertised by radar: %v", mutation, info.Endpoints)
		}
	}
	if !strings.Contains(joined, "/api/automation/status") || !strings.Contains(joined, "/api/snapshot") {
		t.Fatalf("read-only endpoints not advertised: %v", info.Endpoints)
	}
}

func TestProbePortDoodlebookHandshake(t *testing.T) {
	srv := serveJSON(t, map[string]string{
		"/healthz":   `{"ok":true,"service":"doodlebook"}`,
		"/v1/models": `{"object":"list","data":[{"id":"auto","owned_by":"doodlebook"},{"id":"ollama/llama3.2","owned_by":"ollama"}]}`,
	})
	info, ok := probePort(loopbackPort(t, srv.URL), "doodlebook")
	if !ok {
		t.Fatal("expected doodlebook listener")
	}
	if info.Identity != "doodlebook" {
		t.Fatalf("expected doodlebook identity, got %q", info.Identity)
	}
	if info.ModelsCount != 2 || len(info.Models) != 2 || info.Models[0] != "auto" {
		t.Fatalf("unexpected doodlebook models: count=%d models=%v", info.ModelsCount, info.Models)
	}
}

func TestProbePortOllamaHandshake(t *testing.T) {
	srv := serveJSON(t, map[string]string{
		"/api/tags": `{"models":[{"name":"llama3.2:latest","model":"llama3.2:latest"},{"name":"qwen2.5:7b"}]}`,
	})
	info, ok := probePort(loopbackPort(t, srv.URL), "ollama")
	if !ok {
		t.Fatal("expected Ollama listener")
	}
	if info.Identity != "ollama" {
		t.Fatalf("expected ollama identity, got %q", info.Identity)
	}
	if len(info.Models) != 2 || info.Models[0] != "llama3.2:latest" || info.Models[1] != "qwen2.5:7b" {
		t.Fatalf("ollama models not captured: %v", info.Models)
	}
	if info.ModelsCount != 2 {
		t.Fatalf("expected count 2, got %d", info.ModelsCount)
	}
}

func TestProbePortLMStudioHandshake(t *testing.T) {
	srv := serveJSON(t, map[string]string{
		"/v1/models": `{"data":[{"id":"local-model","owned_by":"organization_owner"}]}`,
	})
	info, ok := probePort(loopbackPort(t, srv.URL), "lmstudio")
	if !ok {
		t.Fatal("expected LM Studio listener")
	}
	if info.Identity != "lmstudio" {
		t.Fatalf("expected lmstudio identity, got %q", info.Identity)
	}
	if len(info.Models) != 1 || info.Models[0] != "local-model" {
		t.Fatalf("lmstudio models not captured: %v", info.Models)
	}
}

func TestProbePortRejectsUnreachablePort(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	port := loopbackPort(t, srv.URL)
	srv.Close()
	if _, ok := probePort(port, "magpie"); ok {
		t.Fatal("expected a closed port to be reported as absent")
	}
}

func TestHandshakeSurvivesMalformedBody(t *testing.T) {
	srv := serveJSON(t, map[string]string{
		"/":         `not json at all`,
		"/healthz":  `{"service":`,
		"/api/tags": `[]`,
	})
	port := loopbackPort(t, srv.URL)
	for _, name := range []string{"magpie", "taskos", "ollama"} {
		info, ok := probePort(port, name)
		if !ok {
			t.Fatalf("%s: expected listener", name)
		}
		if info.Name != name || info.Port != port {
			t.Fatalf("%s: base identity clobbered: %+v", name, info)
		}
	}
}

func TestIsLoopbackPortRejectsInvalidAndNonLoopback(t *testing.T) {
	// Valid loopback ports are allowed.
	for _, port := range []int{1, 80, 1234, 3425, 4550, 65535} {
		if !isLoopbackPort(port) {
			t.Fatalf("expected loopback port %d to be allowed", port)
		}
	}
	// Out-of-range TCP ports are rejected.
	for _, port := range []int{-1, 0, 65536, 70000, 1 << 20} {
		if isLoopbackPort(port) {
			t.Fatalf("expected invalid port %d to be rejected", port)
		}
	}
	// The host the radar dials must resolve to a loopback address.
	addr, err := net.ResolveIPAddr("ip", loopbackHost)
	if err != nil {
		t.Fatalf("cannot resolve %s: %v", loopbackHost, err)
	}
	if !addr.IP.IsLoopback() {
		t.Fatalf("%s does not resolve to a loopback address: %s", loopbackHost, addr.IP)
	}
}

func TestCollectWarningSignalsReadsLiveHostWithoutMutation(t *testing.T) {
	signals := collectWarningSignals(Services{})
	// The query is read-only and platform dependent; the only invariant is that
	// a non-loopback bind, if reported, names the Magpie port.
	if signals.MagpieNonLoopbackBind != "" && !strings.HasSuffix(signals.MagpieNonLoopbackBind, fmt.Sprintf(":%d", magpiePort)) {
		t.Fatalf("unexpected non-loopback bind %q", signals.MagpieNonLoopbackBind)
	}
	if signals.TaskOSPIDPort < 0 || signals.TaskOSPIDPort > 65535 {
		t.Fatalf("pid file reports an invalid TCP port %d", signals.TaskOSPIDPort)
	}
}
