package webhost

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/A-L-L-A-H/mw-agyhost/internal/approvals"
	"github.com/A-L-L-A-H/mw-agyhost/internal/chat"
	"github.com/A-L-L-A-H/mw-agyhost/internal/config"
	"github.com/A-L-L-A-H/mw-agyhost/internal/discovery"
	"github.com/A-L-L-A-H/mw-agyhost/internal/integrations"
	"github.com/A-L-L-A-H/mw-agyhost/internal/policy"
	"github.com/A-L-L-A-H/mw-agyhost/internal/report"
	"github.com/A-L-L-A-H/mw-agyhost/internal/security"
	"github.com/A-L-L-A-H/mw-agyhost/internal/store"
	"github.com/A-L-L-A-H/mw-agyhost/internal/taskos"
)

//go:embed pages/*.html assets/*
var webAssets embed.FS

// pageTemplates maps a route path to its embedded HTML template.
var pageTemplates = map[string]string{
	"/":             "pages/index.html",
	"/chat":         "pages/chat.html",
	"/integrations": "pages/integrations.html",
	"/approvals":    "pages/approvals.html",
	"/report":       "pages/report.html",
	"/settings":     "pages/settings.html",
	"/mesh":         "pages/mesh.html",
	"/doctor":       "pages/doctor.html",
}

// publicPages is the set of routes that receive the session cookie instead of
// requiring one. Every other route needs the exact agy-host cookie.
// Static assets are public for the same reason the pages are: they carry no
// host data and are needed to render the pages themselves.
var publicPages = map[string]bool{
	"/":             true,
	"/chat":         true,
	"/integrations": true,
	"/approvals":    true,
	"/report":       true,
	"/settings":     true,
	"/mesh":         true,
	"/doctor":       true,
}

// publicAssetPrefix marks the embedded static asset tree as publicly
// readable. Only paths under this prefix bypass the cookie requirement.
const publicAssetPrefix = "/assets/"

// KillSwitchDaemon is the daemon-owned kill-switch mutation path. WebHost must
// not persist kill-switch state itself; the injected daemon owns persistence.
type KillSwitchDaemon interface {
	SetKillSwitch(bool) error
	KillSwitch() bool
}

type Server struct {
	addr            string
	token           string
	csrfToken       string
	chat            *chat.Client
	radar           *discovery.Radar
	taskos          *taskos.Client
	approvals       *approvals.Manager
	dataDir         string
	approvalMu      sync.Mutex
	daemon          KillSwitchDaemon
	approvalReplay  *security.ReplayStore
	replayAvailable bool
	http            *http.Server
	ln              net.Listener
	integrations    *integrations.MCPHub
}

// New keeps the original five-argument constructor. The optional sixth
// argument injects the daemon-owned persistence path.
func New(chatClient *chat.Client, radar *discovery.Radar, taskosClient *taskos.Client, approvalMgr *approvals.Manager, dataDir string, daemon ...KillSwitchDaemon) *Server {
	if approvalMgr == nil {
		approvalMgr = approvals.NewManager()
	}
	var daemonMutator KillSwitchDaemon
	if len(daemon) > 0 && daemon[0] != nil {
		daemonMutator = daemon[0]
	}
	// Generate 32-byte random session token. Fail closed on CSPRNG failure:
	// an empty token can never satisfy the exact-cookie check.
	token := make([]byte, 32)
	_, tokenErr := rand.Read(token)
	// Generate the CSRF token used by every state-changing endpoint.
	csrf := make([]byte, 32)
	_, csrfErr := rand.Read(csrf)

	s := &Server{
		chat:         chatClient,
		radar:        radar,
		taskos:       taskosClient,
		approvals:    approvalMgr,
		dataDir:      dataDir,
		daemon:       daemonMutator,
		integrations: integrations.NewMCPHub(integrations.NewAdapterRegistry()),
	}
	if tokenErr != nil {
		// CSPRNG failure: the session cookie can never match, so every
		// authenticated route fails closed.
		s.token = ""
	} else {
		s.token = base64.RawURLEncoding.EncodeToString(token)
	}
	if csrfErr != nil {
		s.csrfToken = ""
	} else {
		s.csrfToken = base64.RawURLEncoding.EncodeToString(csrf)
	}

	// The durable replay store lives under <dataDir>/state/replay.json so that
	// consumed nonces survive a process restart. Without a configured data
	// directory there is no safe durable location: the kill-switch endpoint
	// must be unavailable rather than writing a security-relevant nonce file
	// relative to the process working directory.
	if strings.TrimSpace(dataDir) == "" {
		s.replayAvailable = false
		return s
	}
	s.replayAvailable = true
	s.approvalReplay = security.NewReplayStore(filepath.Join(dataDir, "state", "replay.json"))
	return s
}

// ServeHTTP implements http.Handler so tests (and callers) can drive the
// server through httptest.NewRecorder without needing the unexported handler.
// If Start() was never called there is no bound listener or handler chain, so
// the request fails closed with 503 instead of dereferencing a nil server.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if s == nil || s.http == nil || s.http.Handler == nil {
		http.Error(w, "server not started", http.StatusServiceUnavailable)
		return
	}
	s.http.Handler.ServeHTTP(w, r)
}

func (s *Server) Start(ctx context.Context) error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	s.ln = ln
	s.addr = "http://" + ln.Addr().String()
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleRoot)
	mux.HandleFunc("/chat", s.handlePage)
	mux.HandleFunc("/integrations", s.handlePage)
	mux.HandleFunc("/approvals", s.handlePage)
	mux.HandleFunc("/report", s.handlePage)
	mux.HandleFunc("/settings", s.handlePage)
	mux.HandleFunc("/mesh", s.handlePage)
	mux.HandleFunc("/doctor", s.handlePage)
	mux.HandleFunc("/assets/", s.handleAsset)
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/config", s.handleConfig)
	mux.HandleFunc("/api/csrf", s.handleCSRF)
	mux.HandleFunc("/api/discovery", s.handleDiscovery)
	mux.HandleFunc("/api/taskos", s.handleTaskOS)
	mux.HandleFunc("/api/chat", s.handleChat)
	mux.HandleFunc("/api/chat/models", s.handleChatModels)
	mux.HandleFunc("/api/chat/history", s.handleChatHistory)
	mux.HandleFunc("/api/approvals", s.handleApprovals)
	mux.HandleFunc("/api/approvals/decision", s.handleApprovalDecision)
	mux.HandleFunc("/api/report", s.handleReport)
	mux.HandleFunc("/api/settings/kill-switch", s.handleKillSwitch)
	mux.HandleFunc("/api/settings/kill-switch/plan", s.handleKillSwitchPlan)
	mux.HandleFunc("/api/integrations", s.handleIntegrations)
	mux.HandleFunc("/api/integrations/capabilities", s.handleIntegrationCapabilities)
	mux.HandleFunc("/api/integrations/refresh", s.handleIntegrationRefresh)
	mux.HandleFunc("/api/integrations/observatory/start", s.handleObservatoryStart)
	mux.HandleFunc("/api/sweeper/audit", s.handleSweeperAudit)
	mux.HandleFunc("/api/sweeper/empire", s.handleSweeperEmpire)
	mux.HandleFunc("/api/sweeper/watchdog", s.handleSweeperWatchdog)
	mux.HandleFunc("/.well-known/agy-capabilities", s.handleCapabilities)

	s.http = &http.Server{Handler: s.authMiddleware(mux), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		_ = s.http.Close()
	}()
	go func() { _ = s.http.Serve(ln) }()

	// Load chat session history into memory on startup.
	if err := DefaultChatSessionMgr.Start(ctx); err != nil {
		return fmt.Errorf("start chat session manager: %w", err)
	}

	return nil
}

func (s *Server) Addr() string { return s.addr }

func (s *Server) Stop() error {
	_ = DefaultChatSessionMgr.Stop()
	if s.http != nil {
		return s.http.Close()
	}
	return nil
}

func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.allowedHost(r.Host) {
			http.Error(w, "host not allowed", http.StatusForbidden)
			return
		}
		if publicPages[r.URL.Path] || strings.HasPrefix(r.URL.Path, publicAssetPrefix) {
			http.SetCookie(w, &http.Cookie{
				Name: "agy-host", Value: s.token, Path: "/", HttpOnly: true,
				SameSite: http.SameSiteStrictMode,
			})
		} else if !s.hasExactCookie(r) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// allowedHost requires the exact loopback Host and exact listener port of
// this Server. Loopback aliases (127.0.0.1 and localhost) are accepted only when
// paired with the active listener port.
func (s *Server) allowedHost(hostport string) bool {
	if s == nil {
		return false
	}
	hostport = strings.TrimSpace(hostport)
	if hostport == "" {
		return false
	}

	listenerAddress := ""
	if s.ln != nil {
		listenerAddress = s.ln.Addr().String()
	} else if s.addr != "" {
		listenerURL, err := url.Parse(s.addr)
		if err == nil {
			listenerAddress = listenerURL.Host
		}
	}
	if listenerAddress == "" {
		return false
	}

	listenerHost, listenerPort, err := net.SplitHostPort(listenerAddress)
	if err != nil {
		return false
	}
	requestHost, requestPort, err := net.SplitHostPort(hostport)
	if err != nil {
		return false
	}
	if requestPort != listenerPort {
		return false
	}
	if !exactLoopbackName(requestHost) {
		return false
	}
	if listenerHost == "" || !exactLoopbackName(listenerHost) {
		return false
	}
	return true
}

func exactLoopbackName(host string) bool {
	host = strings.TrimSpace(host)
	return host == "127.0.0.1" || strings.EqualFold(host, "localhost")
}

func (s *Server) hasExactCookie(r *http.Request) bool {
	matches := 0
	for _, c := range r.Cookies() {
		if c.Name != "agy-host" {
			continue
		}
		matches++
		if c.Value != s.token {
			return false
		}
	}
	return matches == 1
}

func (s *Server) sameOriginRequest(r *http.Request) bool {
	if s == nil || r == nil || s.addr == "" || r.URL == nil || r.Host == "" {
		return false
	}
	if !s.allowedHost(r.Host) {
		return false
	}
	if fetchSite := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")); fetchSite != "" {
		if !strings.EqualFold(fetchSite, "same-origin") && !strings.EqualFold(fetchSite, "none") {
			return false
		}
	}

	listenerURL, err := url.Parse(s.addr)
	if err != nil || !strings.EqualFold(listenerURL.Scheme, "http") || listenerURL.Host == "" {
		return false
	}
	listenerHost, listenerPort, err := net.SplitHostPort(listenerURL.Host)
	if err != nil {
		return false
	}
	requestHost, requestPort, err := net.SplitHostPort(r.Host)
	if err != nil || requestPort != listenerPort || !exactLoopbackName(requestHost) || !exactLoopbackName(listenerHost) {
		return false
	}

	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return false
	}

	if fetchSite := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")); fetchSite != "" {
		if !strings.EqualFold(fetchSite, "same-origin") && !strings.EqualFold(fetchSite, "none") {
			return false
		}
	}

	u, err := url.Parse(origin)
	if err != nil || !strings.EqualFold(u.Scheme, "http") || u.Host == "" {
		return false
	}
	if u.User != nil || u.Opaque != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	if u.Path != "" && u.Path != "/" {
		return false
	}
	if !sameExactLoopbackHostPort(u.Host, r.Host) {
		return false
	}

	if referer := strings.TrimSpace(r.Header.Get("Referer")); referer != "" {
		ru, err := url.Parse(referer)
		if err != nil || !strings.EqualFold(ru.Scheme, "http") || ru.Host == "" {
			return false
		}
		if ru.User != nil || ru.Opaque != "" || ru.Fragment != "" {
			return false
		}
		if !sameExactLoopbackHostPort(ru.Host, r.Host) {
			return false
		}
	}

	return true
}

func sameExactLoopbackHostPort(a, b string) bool {
	aHost, aPort, err := net.SplitHostPort(a)
	if err != nil || !exactLoopbackName(aHost) {
		return false
	}
	bHost, bPort, err := net.SplitHostPort(b)
	if err != nil || !exactLoopbackName(bHost) {
		return false
	}
	return aPort == bPort && strings.EqualFold(aHost, bHost)
}

// handleRoot serves the home page.
func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	s.renderPage(w, "/")
}

// handlePage serves any of the embedded static HTML pages.
func (s *Server) handlePage(w http.ResponseWriter, r *http.Request) {
	if _, ok := pageTemplates[r.URL.Path]; !ok {
		http.NotFound(w, r)
		return
	}
	s.renderPage(w, r.URL.Path)
}

// renderPage writes an embedded HTML page with the correct content type.
func (s *Server) renderPage(w http.ResponseWriter, path string) {
	name, ok := pageTemplates[path]
	if !ok {
		http.NotFound(w, nil)
		return
	}
	body, err := webAssets.ReadFile(name)
	if err != nil {
		http.Error(w, "page unavailable", http.StatusInternalServerError)
		return
	}
	page := strings.ReplaceAll(string(body), csrfPlaceholder, s.csrfToken)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; script-src 'self'; connect-src 'self'; img-src 'self' data:; form-action 'none'; base-uri 'none'; frame-ancestors 'none'")
	_, _ = w.Write([]byte(page))
}

// handleAsset serves the embedded CSS/JS assets. Only files under assets/ are
// reachable and only with an exact content type.
func (s *Server) handleAsset(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	if !strings.HasPrefix(name, "assets/") || strings.Contains(name, "..") {
		http.NotFound(w, r)
		return
	}
	body, err := webAssets.ReadFile(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	switch {
	case strings.HasSuffix(name, ".css"):
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case strings.HasSuffix(name, ".js"):
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	default:
		http.NotFound(w, r)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(body)
}

func (s *Server) killSwitchActive() bool {
	if s.daemon != nil {
		return s.daemon.KillSwitch()
	}
	return false
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"ok": true, "address": s.addr, "posture": "local-first-read-only", "kill_switch": s.killSwitchActive()})
}

// configView is the read-only, non-secret projection of the host configuration
// that the Settings page renders. Every field is a display value read from the
// local configuration: API keys, tokens, passwords, and provider URLs are
// deliberately absent, and no field is derived from anything but config.Config.
type configView struct {
	// SafetyTier is the normalized safety tier name (for example
	// "Tier0-silent-read-only"). It is a label, not an action tier.
	SafetyTier string `json:"safety_tier"`
	// Egress is the egress posture ("deny" under the fail-closed policy).
	Egress string `json:"egress"`
	// MutationsAllowed reports whether the policy permits host mutations.
	MutationsAllowed bool `json:"mutations_allowed"`
	// KillSwitch reports the daemon-owned kill-switch state.
	KillSwitch bool `json:"kill_switch"`
	// Telemetry reports whether telemetry is enabled (always false by policy).
	Telemetry bool `json:"telemetry"`
	// LoopbackOnly reports whether chat traffic is restricted to loopback.
	LoopbackOnly bool `json:"loopback_only"`
	// ReportSchedule is the configured local daily-report time (for example
	// "08:00"), and ReportEnabled reports whether reporting is switched on.
	ReportSchedule string `json:"report_schedule"`
	ReportEnabled  bool   `json:"report_enabled"`
	// ChatBackend is the configured default chat provider name.
	ChatBackend string `json:"chat_backend"`
	// DataDir is the configured host data directory path.
	DataDir string `json:"data_dir"`
}

// handleConfig serves a read-only summary of the local host configuration.
//
// It is deliberately narrow: GET only, no mutation path, and no secret
// material. The response contains only display fields that exist in
// config.Config — API keys, tokens, passwords and provider URLs (which may
// embed credentials) are never included. When the configuration cannot be
// read, the endpoint reports the safe defaults rather than failing open.
func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// config.Load falls back to the fail-closed defaults when no config file
	// exists yet, so the endpoint always has truthful values to report. It
	// performs the same schema normalization the daemon performs at startup,
	// so the reported posture is exactly the posture the daemon runs under
	// (never a stale or unsafe value straight from the file).
	cfg, err := config.Load()
	if err != nil {
		cfg = config.Default()
	}

	view := configView{
		SafetyTier:       policy.Tier(cfg.Safety.SafetyTier).String(),
		Egress:           cfg.Safety.Egress,
		MutationsAllowed: cfg.Safety.AllowMutations,
		KillSwitch:       s.killSwitchActive(),
		Telemetry:        cfg.Safety.Telemetry,
		LoopbackOnly:     cfg.Chat.LoopbackOnly,
		ReportSchedule:   cfg.Reporting.Schedule,
		ReportEnabled:    cfg.Reporting.Enabled,
		ChatBackend:      cfg.Chat.DefaultProvider,
		DataDir:          cfg.Host.DataDir,
	}
	// The running daemon may use a data directory that the on-disk config
	// does not name (for example a default location). Prefer the live value
	// so the page reports where state actually lives.
	if s.dataDir != "" {
		view.DataDir = s.dataDir
	}
	writeJSON(w, view)
}

func (s *Server) handleDiscovery(w http.ResponseWriter, r *http.Request) {
	if s.radar == nil {
		writeJSON(w, discovery.DiscoveryState{Services: []discovery.ServiceInfo{}})
		return
	}
	writeJSON(w, s.radar.GetState())
}

func (s *Server) handleTaskOS(w http.ResponseWriter, r *http.Request) {
	if s.taskos == nil {
		writeJSON(w, taskos.Status{Warnings: []string{"TaskOS client unavailable"}})
		return
	}
	writeJSON(w, s.taskos.Status(r.Context()))
}

type chatRequest struct {
	Message string `json:"message"`
	// Model is an optional model identifier selected from the local provider
	// catalogue. It only changes the request body sent to an already
	// validated loopback provider; it never changes the destination.
	Model string `json:"model,omitempty"`
	// ConversationID lets the page keep one history entry per conversation
	// instead of one per message. It is only a history key, never a path or
	// a provider selector; chatConversationID validates it.
	ConversationID string `json:"conversation_id,omitempty"`
}

// chatConversationID validates a client-supplied conversation identifier and
// falls back to a fresh random one. Allowed characters keep it safe to use as
// a JSONL key and as a DOM attribute value on the client.
func chatConversationID(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw != "" && len(raw) <= 64 {
		valid := true
		for _, r := range raw {
			// De Morgan applied to the "is alphanumeric, dash or underscore"
			// predicate so staticcheck's QF1001 stays quiet without adding an
			// extra helper indirection.
			if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' && r != '_' {
				valid = false
				break
			}
		}
		if valid {
			return raw
		}
	}
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("session-%d", time.Now().UnixNano())
	}
	return fmt.Sprintf("%x", buf)
}

// recordChatSession stores a redacted session entry after a completed chat
// exchange. History is best-effort: a failure is reported on stderr but never
// turns a successful response into an error.
func (s *Server) recordChatSession(conversationID, selectedModel string) {
	if s.chat == nil {
		return
	}
	summary := s.chat.PrimaryProvider()
	model := selectedModel
	if model == "" {
		model = summary.Model
	}
	port := 0
	if u, err := url.Parse(summary.BaseURL); err == nil {
		if p, err := strconv.Atoi(u.Port()); err == nil {
			port = p
		}
	}
	if err := DefaultChatSessionMgr.AddSession(Session{
		ConversationID: conversationID,
		Model:          model,
		Backend:        summary.Name,
		URL:            summary.BaseURL,
		Port:           port,
	}); err != nil {
		fmt.Fprintf(os.Stderr, "[webhost] warning: chat session history not saved: %v\n", err)
	}
}

// handleChatModels returns the local model catalogue used by the chat model
// picker. It is read-only: the underlying client only probes loopback
// providers on the model's /models endpoint.
func (s *Server) handleChatModels(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.chat == nil {
		writeJSON(w, chat.ModelsResponse{Models: []chat.ModelInfo{}, Warnings: []string{"Chat client unavailable"}})
		return
	}
	response, err := s.chat.GetModels()
	if err != nil {
		// A provider that is offline is not a server fault: the picker still
		// needs a usable fallback list plus an explicit warning.
		response.Warnings = append(response.Warnings, "Model catalogue unavailable: "+err.Error())
	}
	if response.Models == nil {
		response.Models = []chat.ModelInfo{}
	}
	if response.Warnings == nil {
		response.Warnings = []string{}
	}
	writeJSON(w, response)
}

func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.sameOriginRequest(r) {
		http.Error(w, "cross-site mutation rejected", http.StatusForbidden)
		return
	}
	if !s.csrfValid(r) {
		http.Error(w, "csrf token required", http.StatusForbidden)
		return
	}
	var req chatRequest
	if err := strictJSONDecode(r.Body, &req, 4<<20); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if req.Message == "" {
		http.Error(w, "empty message", http.StatusBadRequest)
		return
	}
	if s.chat == nil {
		http.Error(w, "chat unavailable", http.StatusServiceUnavailable)
		return
	}
	system := `You are AGY Host Assistant. Local-first, read-only by default. Never propose shell execution or destructive actions. If you need a tool, respond with JSON: {"capability":"host.status"} using only host.status, discovery.list, taskos.snapshot, report.latest, doctor.check, sweeper.audit, sweeper.empire.`
	messages := []chat.Message{{Role: "system", Content: system}, {Role: "user", Content: req.Message}}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	var final strings.Builder
	for chunk := range s.chat.ChatStreamWithModel(r.Context(), messages, req.Model) {
		if chunk.Content != "" {
			_, _ = w.Write([]byte(chunk.Content))
			final.WriteString(chunk.Content)
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}
	}
	proposal, err := chat.ParseProposal(chat.WrapUntrusted(final.String()))
	if err == nil && chat.IsReadOnlyAllowed(proposal.Capability) && chat.RejectShellProposals(proposal) == nil {
		_, _ = w.Write([]byte("\n\n[read-only tool allowed: " + proposal.Capability + "]"))
	}
	if final.Len() > 0 {
		s.recordChatSession(chatConversationID(req.ConversationID), req.Model)
	}
}

// approvalView is the sanitized, UI-facing projection of an approval request.
// It intentionally omits signatures, public keys, evidence blobs, and any
// other internal proof material.
type approvalView struct {
	ID        string    `json:"id"`
	Action    string    `json:"action"`
	Tier      string    `json:"tier"`
	Status    string    `json:"status"`
	Created   time.Time `json:"created"`
	Expires   time.Time `json:"expires"`
	Nonce     string    `json:"nonce"`
	PlanHash  string    `json:"plan_hash"`
	Rollback  string    `json:"rollback_id"`
	Active    *bool     `json:"active,omitempty"`
	Confirmed bool      `json:"confirmed"`
	Approved  bool      `json:"approved"`
}

func approvalViewFor(req *approvals.Request) approvalView {
	if req == nil {
		return approvalView{}
	}
	view := approvalView{
		ID:        req.ID,
		Action:    req.Action,
		Tier:      req.Tier.String(),
		Status:    req.Status,
		Created:   req.Created,
		Expires:   req.Expires,
		Nonce:     req.Nonce,
		PlanHash:  req.PlanHash,
		Rollback:  req.Identity,
		Confirmed: req.Confirmed,
		Approved:  req.Status == "approved",
	}
	if req.KillSwitch != nil {
		active := req.KillSwitch.Active
		view.Active = &active
	}
	return view
}

func (s *Server) handleApprovals(w http.ResponseWriter, r *http.Request) {
	if s.approvals == nil {
		writeJSON(w, []any{})
		return
	}
	requests := s.approvals.List()
	views := make([]approvalView, 0, len(requests))
	for i := range requests {
		views = append(views, approvalViewFor(&requests[i]))
	}
	writeJSON(w, views)
}

func (s *Server) handleReport(w http.ResponseWriter, r *http.Request) {
	if s.dataDir == "" {
		http.Error(w, "reporting unavailable", http.StatusServiceUnavailable)
		return
	}
	path, err := report.Latest(s.dataDir)
	if err != nil {
		http.Error(w, "no report yet", http.StatusNotFound)
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		http.Error(w, "read failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	_, _ = w.Write(b)
}

// killSwitchRequest is deliberately exact. The wire shape is exactly
// {active, request_id, nonce, confirm}: the caller can never supply plan
// bytes, hashes, signatures, or validity booleans as proof.
type killSwitchRequest struct {
	Active    *bool  `json:"active"`
	RequestID string `json:"request_id"`
	Nonce     string `json:"nonce"`
	Confirm   string `json:"confirm"`
}

// killSwitchPlanRequest creates a typed, canonical kill-switch plan owned by
// the approvals Manager. The client only chooses the desired state.
type killSwitchPlanRequest struct {
	Active *bool `json:"active"`
}

// approvalDecisionRequest records an explicit approve/defer decision for a
// pending approval request.
type approvalDecisionRequest struct {
	Decision  string `json:"decision"`
	RequestID string `json:"request_id"`
	Nonce     string `json:"nonce"`
	Confirm   string `json:"confirm"`
}

// csrfHeader is the custom header the browser must echo with every mutation.
const csrfHeader = "X-CSRF-Token"

// csrfValid reports whether the request carries the exact CSRF token issued
// by this server. Comparison is constant-time and the token is never accepted
// from a query parameter or cookie.
func (s *Server) csrfValid(r *http.Request) bool {
	if s == nil || r == nil || s.csrfToken == "" {
		return false
	}
	provided := strings.TrimSpace(r.Header.Get(csrfHeader))
	if provided == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(s.csrfToken)) == 1
}

// csrfPlaceholder is substituted with the per-process CSRF token when a page
// is rendered. Pages are static embedded files; the token is issued only to
// same-origin visitors of this loopback server.
const csrfPlaceholder = "__AGY_CSRF_TOKEN__"

// handleCSRF issues the same-origin CSRF token used by mutation endpoints.
// The token is also embedded into rendered pages via the csrfPlaceholder.
func (s *Server) handleCSRF(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.allowedHost(r.Host) {
		http.Error(w, "host not allowed", http.StatusForbidden)
		return
	}
	if fetchSite := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")); fetchSite != "" {
		if !strings.EqualFold(fetchSite, "same-origin") && !strings.EqualFold(fetchSite, "none") {
			http.Error(w, "cross-site request rejected", http.StatusForbidden)
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, map[string]any{"csrf_token": s.csrfToken})
}

func (s *Server) handleKillSwitchPlan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.sameOriginRequest(r) {
		writeJSONError(w, "cross-site mutation rejected", http.StatusForbidden)
		return
	}
	if !s.csrfValid(r) {
		writeJSONError(w, "csrf token required", http.StatusForbidden)
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || !strings.EqualFold(mediaType, "application/json") {
		writeJSONError(w, "content-type must be application/json", http.StatusUnsupportedMediaType)
		return
	}
	var req killSwitchPlanRequest
	if err := strictJSONDecode(r.Body, &req, 1<<20); err != nil {
		writeJSONError(w, "bad request", http.StatusBadRequest)
		return
	}
	if req.Active == nil {
		writeJSONError(w, "active bool required", http.StatusBadRequest)
		return
	}
	if s.approvals == nil {
		writeJSONError(w, "approval manager unavailable", http.StatusServiceUnavailable)
		return
	}
	planReq, err := s.approvals.RequestKillSwitch(*req.Active)
	if err != nil {
		writeJSONError(w, "could not create kill-switch plan", http.StatusInternalServerError)
		return
	}
	writeJSON(w, approvalViewFor(planReq))
}

// handleApprovalDecision approves or defers a pending approval request. The
// kill-switch action is applied through /api/settings/kill-switch so that the
// daemon-owned persistence path stays in one place.
func (s *Server) handleApprovalDecision(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.sameOriginRequest(r) {
		writeJSONError(w, "cross-site mutation rejected", http.StatusForbidden)
		return
	}
	if !s.csrfValid(r) {
		writeJSONError(w, "csrf token required", http.StatusForbidden)
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || !strings.EqualFold(mediaType, "application/json") {
		writeJSONError(w, "content-type must be application/json", http.StatusUnsupportedMediaType)
		return
	}
	var req approvalDecisionRequest
	if err := strictJSONDecode(r.Body, &req, 1<<20); err != nil {
		writeJSONError(w, "bad request", http.StatusBadRequest)
		return
	}
	if s.approvals == nil {
		writeJSONError(w, "approval manager unavailable", http.StatusServiceUnavailable)
		return
	}
	decision := strings.ToLower(strings.TrimSpace(req.Decision))
	switch decision {
	case "defer":
		if err := s.approvals.Deny(req.RequestID, req.Nonce); err != nil {
			writeJSONError(w, "defer failed: "+err.Error(), http.StatusForbidden)
			return
		}
		writeJSON(w, map[string]any{"status": "deferred", "request_id": req.RequestID})
	case "approve":
		if req.RequestID == "" || req.Nonce == "" {
			writeJSONError(w, "request_id and nonce required", http.StatusBadRequest)
			return
		}
		pending := s.findApproval(req.RequestID)
		if pending == nil {
			writeJSONError(w, "unknown request", http.StatusNotFound)
			return
		}
		if pending.Action == "kill-switch" {
			writeJSONError(w, "use the kill-switch endpoint to apply a kill-switch decision", http.StatusBadRequest)
			return
		}
		confirm := strings.TrimSpace(req.Confirm)
		if confirm == "" {
			confirm = "EXPLICIT_CONFIRM"
		}
		if _, err := s.approvals.ApproveRequest(req.RequestID, req.Nonce, confirm, false); err != nil {
			writeJSONError(w, "approval failed: "+err.Error(), http.StatusForbidden)
			return
		}
		writeJSON(w, map[string]any{"status": "approved", "request_id": req.RequestID})
	default:
		writeJSONError(w, "decision must be approve or defer", http.StatusBadRequest)
		return
	}
}

func (s *Server) findApproval(id string) *approvals.Request {
	if s.approvals == nil {
		return nil
	}
	for _, item := range s.approvals.List() {
		if item.ID == id {
			copied := item
			return &copied
		}
	}
	return nil
}

func (s *Server) handleKillSwitch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.sameOriginRequest(r) {
		writeJSONError(w, "cross-site mutation rejected", http.StatusForbidden)
		return
	}
	if !s.csrfValid(r) {
		writeJSONError(w, "csrf token required", http.StatusForbidden)
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || !strings.EqualFold(mediaType, "application/json") {
		writeJSONError(w, "content-type must be application/json", http.StatusUnsupportedMediaType)
		return
	}

	var req killSwitchRequest
	if err := strictJSONDecode(r.Body, &req, 1<<20); err != nil {
		writeJSONError(w, "bad request", http.StatusBadRequest)
		return
	}
	if req.Active == nil {
		writeJSONError(w, "active bool required", http.StatusBadRequest)
		return
	}
	if req.RequestID == "" || req.Nonce == "" || strings.TrimSpace(req.Confirm) == "" {
		writeJSONError(w, "request_id, nonce and confirm required", http.StatusBadRequest)
		return
	}
	if s.daemon == nil {
		writeJSONError(w, "daemon kill-switch unavailable", http.StatusServiceUnavailable)
		return
	}
	if s.approvals == nil {
		writeJSONError(w, "approval manager unavailable", http.StatusServiceUnavailable)
		return
	}
	if !s.replayAvailable || s.approvalReplay == nil {
		writeJSONError(w, "approval replay store unavailable: data directory is not configured", http.StatusServiceUnavailable)
		return
	}

	active := *req.Active

	s.approvalMu.Lock()
	defer s.approvalMu.Unlock()

	// The Manager owns the approval decision: it validates the pending typed
	// plan, the canonical plan hash, the nonce, the requested state, and the
	// typed confirmation, then consumes the request exactly once.
	if err := s.approvals.ApproveKillSwitch(req.RequestID, req.Nonce, active, req.Confirm); err != nil {
		writeJSONError(w, "approval rejected: "+err.Error(), http.StatusForbidden)
		return
	}

	// The durable replay record is committed BEFORE the daemon mutation and is
	// never removed afterwards: an uncertain apply must fail closed and
	// require a fresh approval.
	expiry := time.Now().UTC().Add(security.MaxTokenLifetime)
	if err := s.approvalReplay.CheckAndMark(req.Nonce, expiry); err != nil {
		// A genuine nonce replay is a client error (403). Any other failure —
		// unreadable, corrupt, or unpersistable replay state — means the nonce
		// history is unknown, so the mutation must fail closed with 5xx.
		if security.IsReplay(err) {
			writeJSONError(w, "approval nonce replay", http.StatusForbidden)
		} else {
			writeJSONError(w, "approval replay store unavailable", http.StatusInternalServerError)
		}
		return
	}

	if err := s.daemon.SetKillSwitch(active); err != nil {
		writeJSONError(w, "daemon kill-switch persistence failed", http.StatusInternalServerError)
		return
	}
	if s.killSwitchActive() != active {
		writeJSONError(w, "daemon kill-switch state verification failed", http.StatusInternalServerError)
		return
	}
	if s.approvals != nil {
		s.approvals.KillSwitch(active)
	}

	writeJSON(w, map[string]any{"kill_switch": s.killSwitchActive(), "status": "applied"})
}

func strictJSONDecode(r io.Reader, dst any, maxBytes int64) error {
	b, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return err
	}
	if int64(len(b)) > maxBytes {
		return fmt.Errorf("JSON body exceeds byte limit")
	}

	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return fmt.Errorf("multiple JSON values")
		}
		return err
	}

	dupDec := json.NewDecoder(bytes.NewReader(b))
	duplicate, err := hasDuplicateJSONKey(dupDec)
	if err != nil {
		return err
	}
	if duplicate {
		return fmt.Errorf("duplicate JSON key")
	}
	return nil
}

func hasDuplicateJSONKey(dec *json.Decoder) (bool, error) {
	tok, err := dec.Token()
	if err != nil {
		return false, err
	}
	switch delim := tok.(type) {
	case json.Delim:
		switch delim {
		case '{':
			seen := make(map[string]struct{})
			for dec.More() {
				k, err := dec.Token()
				if err != nil {
					return false, err
				}
				key, ok := k.(string)
				if !ok {
					return false, fmt.Errorf("invalid JSON object key")
				}
				if _, exists := seen[key]; exists {
					return true, nil
				}
				seen[key] = struct{}{}
				duplicate, err := hasDuplicateJSONKey(dec)
				if err != nil {
					return false, err
				}
				if duplicate {
					return true, nil
				}
			}
			_, err = dec.Token()
			return false, err
		case '[':
			for dec.More() {
				duplicate, err := hasDuplicateJSONKey(dec)
				if err != nil {
					return false, err
				}
				if duplicate {
					return true, nil
				}
			}
			_, err = dec.Token()
			return false, err
		}
	}
	return false, nil
}

func (s *Server) handleCapabilities(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, integrations.WellKnownCapabilities())
}

// handleIntegrations lists the registered local adapters.
func (s *Server) handleIntegrations(w http.ResponseWriter, r *http.Request) {
	if s.integrations == nil {
		writeJSON(w, map[string]any{"adapters": []string{}})
		return
	}
	writeJSON(w, map[string]any{"adapters": s.integrations.Registry().ListAdapters()})
}

// handleIntegrationCapabilities returns cached capabilities for local adapters.
func (s *Server) handleIntegrationCapabilities(w http.ResponseWriter, r *http.Request) {
	if s.integrations == nil {
		http.Error(w, "integrations unavailable", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, map[string]any{
		"capabilities": s.integrations.ListAllCapabilities(),
		"updated":      s.integrations.LastUpdate(),
	})
}

// handleIntegrationRefresh re-probes every local adapter. It is a Tier 1
// operation because it performs outbound (loopback-only) network activity.
func (s *Server) handleIntegrationRefresh(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.sameOriginRequest(r) {
		writeJSONError(w, "cross-site mutation rejected", http.StatusForbidden)
		return
	}
	if !s.csrfValid(r) {
		writeJSONError(w, "csrf token required", http.StatusForbidden)
		return
	}
	if s.integrations == nil {
		writeJSONError(w, "integrations unavailable", http.StatusServiceUnavailable)
		return
	}
	if err := s.integrations.RefreshCapabilities(r.Context()); err != nil {
		writeJSONError(w, "refresh failed", http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{
		"status":  "refreshed",
		"updated": s.integrations.LastUpdate(),
	})
}

// handleObservatoryStart is a local-only, read-only informational endpoint. It
// never starts or mutates any service; it only records a local audit entry.
func (s *Server) handleObservatoryStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.sameOriginRequest(r) {
		writeJSONError(w, "cross-site mutation rejected", http.StatusForbidden)
		return
	}
	if !s.csrfValid(r) {
		writeJSONError(w, "csrf token required", http.StatusForbidden)
		return
	}
	// Audit logging (best-effort, no state mutation).
	if s.dataDir != "" {
		if audit, err := store.NewAuditLog(filepath.Join(s.dataDir, "observatory")); err == nil {
			_ = audit.Append("observatory.start", "webhost", map[string]any{"local_only": true})
		}
	}
	writeJSON(w, map[string]any{"status": "recorded", "local_only": true})
}

// API endpoints must return JSON, never plaintext http.Error bodies, so
// browser and programmatic clients can parse failures uniformly.
func writeJSONError(w http.ResponseWriter, message string, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": message, "status": status})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_ = json.NewEncoder(w).Encode(v)
}

type chatHistoryDeleteRequest struct {
	ConversationID string `json:"conversation_id"`
}

func (s *Server) handleChatHistory(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, map[string]any{"sessions": DefaultChatSessionMgr.Sessions()})
	case http.MethodDelete, http.MethodPost:
		if !s.sameOriginRequest(r) {
			writeJSONError(w, "cross-site mutation rejected", http.StatusForbidden)
			return
		}
		if !s.csrfValid(r) {
			writeJSONError(w, "csrf token required", http.StatusForbidden)
			return
		}
		var req chatHistoryDeleteRequest
		if err := strictJSONDecode(r.Body, &req, 1<<20); err != nil {
			writeJSONError(w, "bad request", http.StatusBadRequest)
			return
		}
		if req.ConversationID == "" {
			writeJSONError(w, "conversation_id required", http.StatusBadRequest)
			return
		}
		if err := DefaultChatSessionMgr.RemoveSession(req.ConversationID); err != nil {
			writeJSONError(w, "remove session failed: "+err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"status": "deleted", "conversation_id": req.ConversationID})
	default:
		writeJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
