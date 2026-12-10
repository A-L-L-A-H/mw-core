package chat

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseProposal(t *testing.T) {
	raw := `Here is my proposal {"capability":"host.status","args":{"x":1},"reason":"check"}`
	p, err := ParseProposal(raw)
	if err != nil {
		t.Fatal(err)
	}
	if p.Capability != "host.status" {
		t.Fatalf("unexpected capability %q", p.Capability)
	}
	if !IsReadOnlyAllowed(p.Capability) {
		t.Fatal("host.status should be allowed")
	}
}

func TestParseProposalRejectsGarbage(t *testing.T) {
	if _, err := ParseProposal("no json here"); err == nil {
		t.Fatal("expected error")
	}
}

func TestRejectShellProposals(t *testing.T) {
	p := &CapabilityProposal{Capability: "shell.exec"}
	if err := RejectShellProposals(p); err == nil {
		t.Fatal("expected shell rejection")
	}
	ok := &CapabilityProposal{Capability: "host.status"}
	if err := RejectShellProposals(ok); err != nil {
		t.Fatal(err)
	}
}

func TestWrapUntrusted(t *testing.T) {
	out := WrapUntrusted("hello")
	if !strings.Contains(out, UntrustedStart) || !strings.Contains(out, UntrustedEnd) {
		t.Fatal("missing delimiters")
	}
}

func TestChatStreamSSE(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\n"))
		if flusher != nil {
			flusher.Flush()
		}
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer srv.Close()

	c := NewClient(ProviderConfig{Name: "test", BaseURL: srv.URL, Model: "m"})
	chunks := c.ChatStream(context.Background(), []Message{{Role: "user", Content: "hello"}})
	var text string
	for ch := range chunks {
		text += ch.Content
	}
	if text != "hi" {
		t.Fatalf("unexpected text %q", text)
	}
}

func TestChatStreamFallsBackToResponsesEndpoint(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.URL.Path != "/responses" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"delta\":\"resp\"}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer srv.Close()

	c := NewClient(ProviderConfig{Name: "test", BaseURL: srv.URL, Model: "m"})
	chunks := c.ChatStream(context.Background(), []Message{{Role: "user", Content: "hello"}})
	var text string
	for ch := range chunks {
		text += ch.Content
	}
	if text != "resp" {
		t.Fatalf("unexpected text %q", text)
	}
	if len(paths) < 2 || paths[0] != "/chat/completions" || paths[1] != "/responses" {
		t.Fatalf("unexpected fallback ladder %v", paths)
	}
}

func TestChatStreamFallsBackToMessagesEndpoint(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.URL.Path != "/messages" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"message\":{\"content\":\"msg\"}}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer srv.Close()

	c := NewClient(ProviderConfig{Name: "test", BaseURL: srv.URL, Model: "m"})
	chunks := c.ChatStream(context.Background(), []Message{{Role: "user", Content: "hello"}})
	var text string
	for ch := range chunks {
		text += ch.Content
	}
	if text != "msg" {
		t.Fatalf("unexpected text %q", text)
	}
	if len(paths) != 3 || paths[2] != "/messages" {
		t.Fatalf("unexpected fallback ladder %v", paths)
	}
}

func TestGetModels(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"group/never-stuck"},{"id":"group/fs"},{"id":"auto/gemini-flash-latest"}]}`))
	}))
	defer srv.Close()

	c := NewClient(ProviderConfig{Name: "magpie", BaseURL: srv.URL, Model: "group/never-stuck"})
	resp, err := c.GetModels()
	if err != nil {
		t.Fatal(err)
	}
	if resp.Provider != "magpie" {
		t.Fatalf("unexpected provider %q", resp.Provider)
	}
	if resp.Selected != "group/never-stuck" {
		t.Fatalf("unexpected selected model %q", resp.Selected)
	}
	if len(resp.Models) != 3 {
		t.Fatalf("unexpected model count %d", len(resp.Models))
	}
	joined := strings.Join(resp.Warnings, "|")
	if !strings.Contains(joined, "group/fs") {
		t.Fatalf("expected group/fs warning, got %v", resp.Warnings)
	}
	if !strings.Contains(joined, "group namespace") {
		t.Fatalf("expected group namespace warning, got %v", resp.Warnings)
	}
}

func TestModelWarningsGroupFS(t *testing.T) {
	warnings := ModelWarnings([]ModelInfo{{ID: "group/fs"}, {ID: "group/never-stuck"}, {ID: "auto/x"}})
	joined := strings.Join(warnings, "|")
	if !strings.Contains(joined, "group/fs") {
		t.Fatalf("expected group/fs warning, got %v", warnings)
	}
	if !strings.Contains(joined, "filesystem") {
		t.Fatalf("expected filesystem warning, got %v", warnings)
	}
}

func TestValidateLoopbackBaseURL(t *testing.T) {
	good := []string{
		"http://127.0.0.1:3425/v1",
		"http://localhost:1234/v1",
		"http://[::1]:3425/v1",
	}
	for _, raw := range good {
		if err := ValidateLoopbackBaseURL(raw); err != nil {
			t.Fatalf("expected %q valid: %v", raw, err)
		}
	}
	bad := []string{
		"",
		"http://127.0.0.1.evil.com:3425/v1",
		"http://127.0.0.1:3425.evil.com/v1",
		"http://127.0.0.1/v1",
		"http://127.0.0.1:0/v1",
		"http://127.0.0.1:99999/v1",
		"https://api.example.com/v1",
		"ftp://127.0.0.1:21/v1",
		"http://user:pass@127.0.0.1:3425/v1",
	}
	for _, raw := range bad {
		if err := ValidateLoopbackBaseURL(raw); err == nil {
			t.Fatalf("expected %q rejected", raw)
		}
	}
}

func TestChatStreamRejectsNonLoopback(t *testing.T) {
	c := NewClient(ProviderConfig{Name: "remote", BaseURL: "https://api.example.com/v1", Model: "m"})
	chunks := c.ChatStream(context.Background(), []Message{{Role: "user", Content: "x"}})
	var text string
	for ch := range chunks {
		text += ch.Content
	}
	if !strings.Contains(text, "Offline Mode") {
		t.Fatalf("expected offline fallback, got %q", text)
	}
}

func TestMessageJSON(t *testing.T) {
	b, err := json.Marshal(Message{Role: "user", Content: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"role":"user","content":"hi"}` {
		t.Fatalf("unexpected json %s", b)
	}
}

func TestParseProposalRejectsUnbalancedAndEmpty(t *testing.T) {
	for _, raw := range []string{"", "{}", `{"capability":""}`, `prefix {"capability":"host.status"`, `{"capability":"host.status"} trailing }`} {
		p, err := ParseProposal(raw)
		if err == nil && (p == nil || p.Capability == "") {
			t.Fatalf("unexpected successful empty parse for %q", raw)
		}
	}
}

func TestChatStreamWithModelOverridesProviderDefault(t *testing.T) {
	var seenModel string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model string `json:"model"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		seenModel = body.Model
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer srv.Close()

	c := NewClient(ProviderConfig{Name: "test", BaseURL: srv.URL, Model: "default-m"})
	var text string
	for ch := range c.ChatStreamWithModel(context.Background(), []Message{{Role: "user", Content: "hi"}}, "chosen-m") {
		text += ch.Content
	}
	if seenModel != "chosen-m" {
		t.Fatalf("expected chosen-m, got %q", seenModel)
	}
	if text != "ok" {
		t.Fatalf("expected ok, got %q", text)
	}
}

func FuzzChatProposalParse(f *testing.F) {
	f.Add(`Here is my proposal {"capability":"host.status","args":{"x":1},"reason":"check"}`)
	f.Add(`{"capability":"shell.exec","args":{"command":"echo hi"}}`)
	f.Add(`{"capability":""}`)
	f.Add(`no json here`)
	f.Add(`prefix {"reason":"unterminated"}`)

	f.Fuzz(func(t *testing.T, raw string) {
		p, err := ParseProposal(raw)
		if err == nil && (p == nil || p.Capability == "") {
			t.Fatal("successful parse returned an empty proposal")
		}
	})
}

func TestGetModelsWarnsOnUnadvertisedSelectedModel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"group/never-stuck"}]}`))
	}))
	defer srv.Close()

	c := NewClient(ProviderConfig{Name: "magpie", BaseURL: srv.URL, Model: "retired-model"})
	resp, err := c.GetModels()
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(resp.Warnings, "|")
	if !strings.Contains(joined, "retired-model") || !strings.Contains(joined, "not advertised") {
		t.Fatalf("expected unadvertised-model warning, got %v", resp.Warnings)
	}
	if resp.Selected != "retired-model" {
		t.Fatalf("selected model must be reported as configured: %q", resp.Selected)
	}
}

func TestGetModelsAdvertisedSelectionHasNoWarning(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"id":"auto/gemini-flash-latest"}]}`))
	}))
	defer srv.Close()

	c := NewClient(ProviderConfig{Name: "magpie", BaseURL: srv.URL, Model: "auto/gemini-flash-latest"})
	resp, err := c.GetModels()
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Warnings) != 0 {
		t.Fatalf("expected no warnings, got %v", resp.Warnings)
	}
}

func TestGetModelsSkipsUnreachableAndNonLoopbackProviders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"models":[{"id":"llama3.2"}]}`))
	}))
	defer srv.Close()

	c := NewClient(
		ProviderConfig{Name: "remote", BaseURL: "https://api.example.com/v1", Model: "x"},
		ProviderConfig{Name: "dead", BaseURL: "http://127.0.0.1:1/v1", Model: "x"},
		ProviderConfig{Name: "fallback", BaseURL: srv.URL, Model: "llama3.2"},
	)
	resp, err := c.GetModels()
	if err != nil {
		t.Fatal(err)
	}
	if resp.Provider != "fallback" {
		t.Fatalf("expected fallback provider, got %q", resp.Provider)
	}
	if len(resp.Models) != 1 || resp.Models[0].ID != "llama3.2" {
		t.Fatalf("unexpected models %v", resp.Models)
	}
}

func TestGetModelsRejectsNonLoopbackOnlyProvider(t *testing.T) {
	c := NewClient(ProviderConfig{Name: "remote", BaseURL: "https://api.example.com/v1", Model: "m"})
	if _, err := c.GetModels(); err == nil {
		t.Fatal("expected a non-loopback provider to be rejected")
	}
}

func TestDefaultProvidersPrioritizeDoodlebookOverMagpie(t *testing.T) {
	providers := DefaultProviders()
	if len(providers) < 4 {
		t.Fatalf("expected at least 4 default providers, got %d", len(providers))
	}
	if providers[0].Name != "doodlebook" || providers[0].BaseURL != "http://127.0.0.1:8090/v1" {
		t.Fatalf("expected doodlebook primary at 127.0.0.1:8090/v1, got %+v", providers[0])
	}
	if providers[len(providers)-1].Name != "magpie" {
		t.Fatalf("expected magpie de-prioritized last, got %+v", providers[len(providers)-1])
	}
}
