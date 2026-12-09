package chat

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type StreamChunk struct {
	Content string `json:"content"`
	Done    bool   `json:"done"`
	Error   error  `json:"-"`
}

type ProviderConfig struct {
	Name    string
	BaseURL string
	APIKey  string
	Model   string
	Timeout time.Duration
}

type Client struct {
	providers []ProviderConfig
	http      *http.Client
}

func NewClient(providers ...ProviderConfig) *Client {
	if len(providers) == 0 {
		providers = DefaultProviders()
	}
	return &Client{
		providers: providers,
		http:      &http.Client{Timeout: 30 * time.Second},
	}
}

func DefaultProviders() []ProviderConfig {
	return []ProviderConfig{
		{Name: "doodlebook", BaseURL: "http://127.0.0.1:8090/v1", Model: "auto", Timeout: 30 * time.Second},
		{Name: "ollama", BaseURL: "http://127.0.0.1:11434/v1", Model: "llama3.2", Timeout: 20 * time.Second},
		{Name: "lmstudio", BaseURL: "http://127.0.0.1:1234/v1", Model: "local-model", Timeout: 20 * time.Second},
		{Name: "magpie", BaseURL: "http://127.0.0.1:3425/v1", Model: "group/never-stuck", Timeout: 30 * time.Second},
	}
}

// ProviderSummary is a secret-free description of the primary provider. It is
// used for diagnostics (backend and port labels in the UI), never for egress.
type ProviderSummary struct {
	Name    string
	BaseURL string
	Model   string
}

// PrimaryProvider reports the first configured provider. API keys are
// deliberately not part of the summary.
func (c *Client) PrimaryProvider() ProviderSummary {
	if c == nil || len(c.providers) == 0 {
		return ProviderSummary{}
	}
	p := c.providers[0]
	return ProviderSummary{Name: p.Name, BaseURL: p.BaseURL, Model: p.Model}
}

// endpointLadder is the ordered fallback list of chat endpoints tried for
// every provider. All endpoints are read-only from the host-assistant's
// perspective: they only generate completions, they never mutate state.
var endpointLadder = []string{"/chat/completions", "/responses", "/messages"}

// ChatStream streams a completion using each provider's configured model.
func (c *Client) ChatStream(ctx context.Context, messages []Message) <-chan StreamChunk {
	return c.ChatStreamWithModel(ctx, messages, "")
}

// ChatStreamWithModel streams a completion using an explicitly selected model.
// An empty model keeps each provider's configured default. The selection is
// only ever sent to a provider that has already passed
// ValidateLoopbackBaseURL, so choosing a model can never widen the egress
// posture: it changes the request body, not the destination.
func (c *Client) ChatStreamWithModel(ctx context.Context, messages []Message, model string) <-chan StreamChunk {
	out := make(chan StreamChunk, 16)
	go func() {
		defer close(out)
		var lastErr error
		for _, p := range c.providers {
			err := c.tryProvider(ctx, p, model, messages, out)
			if err == nil {
				return
			}
			lastErr = err
		}
		// Offline fallback
		out <- StreamChunk{
			Content: fmt.Sprintf("[Offline Mode] Unable to reach local AI providers (%v). I can still report host status and diagnostics.", lastErr),
			Done:    true,
		}
	}()
	return out
}

func (c *Client) tryProvider(ctx context.Context, p ProviderConfig, model string, messages []Message, out chan<- StreamChunk) error {
	if err := ValidateLoopbackBaseURL(p.BaseURL); err != nil {
		return err
	}

	var lastErr error
	for _, endpoint := range endpointLadder {
		err := c.tryEndpoint(ctx, p, endpoint, model, messages, out)
		if err == nil {
			return nil
		}
		lastErr = err
	}
	return lastErr
}

func (c *Client) tryEndpoint(ctx context.Context, p ProviderConfig, endpoint string, model string, messages []Message, out chan<- StreamChunk) error {
	requestModel := strings.TrimSpace(model)
	if requestModel == "" {
		requestModel = p.Model
	}
	reqBody := map[string]any{
		"model":    requestModel,
		"messages": messages,
		"stream":   true,
	}
	switch endpoint {
	case "/responses":
		reqBody["input"] = messages
		reqBody["messages"] = nil
	case "/messages":
		reqBody["max_tokens"] = 4096
	}
	b, err := json.Marshal(reqBody)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(p.BaseURL, "/")+endpoint, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	if p.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.APIKey)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("provider %s endpoint %s returned %d", p.Name, endpoint, resp.StatusCode)
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			out <- StreamChunk{Done: true}
			return nil
		}
		if content := extractDeltaContent(data); content != "" {
			out <- StreamChunk{Content: content}
		}
	}
	if err := scanner.Err(); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	out <- StreamChunk{Done: true}
	return nil
}

// extractDeltaContent understands the chat-completions, responses, and
// messages stream shapes.
func extractDeltaContent(data string) string {
	var envelope struct {
		Type     string          `json:"type"`
		DeltaRaw json.RawMessage `json:"delta"`
		Choices  []struct {
			Delta struct {
				Content string `json:"content"`
			} `json:"delta"`
		} `json:"choices"`
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal([]byte(data), &envelope); err != nil {
		return ""
	}
	if len(envelope.Choices) > 0 && envelope.Choices[0].Delta.Content != "" {
		return envelope.Choices[0].Delta.Content
	}
	if len(envelope.DeltaRaw) > 0 {
		var deltaText string
		if err := json.Unmarshal(envelope.DeltaRaw, &deltaText); err == nil && deltaText != "" {
			return deltaText
		}
		var deltaObj struct {
			Content string `json:"content"`
		}
		if err := json.Unmarshal(envelope.DeltaRaw, &deltaObj); err == nil && deltaObj.Content != "" {
			return deltaObj.Content
		}
	}
	if envelope.Message.Content != "" {
		return envelope.Message.Content
	}
	for _, c := range envelope.Content {
		if c.Text != "" {
			return c.Text
		}
	}
	return ""
}

// GetModels fetches the model catalogue from the first reachable local
// provider and reports the selected model plus any safety warnings.
func (c *Client) GetModels() (ModelsResponse, error) {
	result := ModelsResponse{Models: []ModelInfo{}, Warnings: []string{}}
	var lastErr error
	for _, p := range c.providers {
		if err := ValidateLoopbackBaseURL(p.BaseURL); err != nil {
			lastErr = err
			continue
		}
		models, err := c.fetchModels(ctxBackground(), p)
		if err != nil {
			lastErr = err
			continue
		}
		result.Provider = p.Name
		result.Models = models
		result.Selected = p.Model
		result.Warnings = append(result.Warnings, ModelWarnings(models)...)
		if p.Model != "" && !modelAdvertised(models, p.Model) {
			result.Warnings = append(result.Warnings, fmt.Sprintf("configured model %q is not advertised by provider %s", p.Model, p.Name))
		}
		return result, nil
	}
	if lastErr == nil {
		lastErr = errors.New("no models available")
	}
	return result, lastErr
}

func (c *Client) fetchModels(ctx context.Context, p ProviderConfig) ([]ModelInfo, error) {
	url := strings.TrimRight(p.BaseURL, "/") + "/models"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if p.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.APIKey)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("provider %s returned %d for /models", p.Name, resp.StatusCode)
	}
	var payload struct {
		Data []struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			OwnedBy string `json:"owned_by"`
		} `json:"data"`
		Models []struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			OwnedBy string `json:"owned_by"`
		} `json:"models"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	models := []ModelInfo{}
	for _, m := range payload.Data {
		models = append(models, ModelInfo{ID: m.ID, Name: m.Name, OwnedBy: m.OwnedBy, Group: strings.HasPrefix(m.ID, "group/"), FS: m.ID == "group/fs"})
	}
	for _, m := range payload.Models {
		models = append(models, ModelInfo{ID: m.ID, Name: m.Name, OwnedBy: m.OwnedBy, Group: strings.HasPrefix(m.ID, "group/"), FS: m.ID == "group/fs"})
	}
	if len(models) == 0 {
		return nil, fmt.Errorf("provider %s returned no models", p.Name)
	}
	return models, nil
}

// ModelWarnings returns warnings for models that need explicit opt-in.
func ModelWarnings(models []ModelInfo) []string {
	warnings := []string{}
	for _, m := range models {
		if m.FS || m.ID == "group/fs" {
			warnings = append(warnings, fmt.Sprintf("model %q enables filesystem access; opt-in only", m.ID))
			continue
		}
		if m.Group || strings.HasPrefix(m.ID, "group/") {
			warnings = append(warnings, fmt.Sprintf("model %q belongs to the group namespace and may require opt-in", m.ID))
		}
	}
	return warnings
}

// modelAdvertised reports whether the selected model appears in the catalogue.
// A mismatch is a warning, never an error: the provider may still route the
// model, but the user deserves to know the picker and the default disagree.
func modelAdvertised(models []ModelInfo, selected string) bool {
	for _, m := range models {
		if m.ID == selected {
			return true
		}
	}
	return false
}

func ctxBackground() context.Context {
	return context.Background()
}

// ValidateLoopbackBaseURL strictly validates that a provider base URL targets
// a loopback host with an explicit valid port.
//
// Only the plain-HTTP scheme is accepted. Every local provider this assistant
// talks to (Doodlebook, Ollama, LM Studio, Magpie) speaks plain HTTP on loopback, and
// accepting HTTPS would imply trusting a local certificate authority that the
// host assistant has no reason to trust. Failing closed here keeps the egress
// posture "loopback-only, no TLS trust store involvement".
func ValidateLoopbackBaseURL(raw string) error {
	if strings.TrimSpace(raw) == "" {
		return errors.New("provider base URL is empty")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid provider base URL: %w", err)
	}
	if u.Scheme != "http" {
		return fmt.Errorf("provider base URL scheme %q is not allowed", u.Scheme)
	}
	if u.User != nil {
		return errors.New("provider base URL must not contain user info")
	}
	if u.RawQuery != "" || u.ForceQuery {
		return errors.New("provider base URL must not contain a query string")
	}
	if u.Fragment != "" {
		return errors.New("provider base URL must not contain a fragment")
	}
	if u.Host == "" {
		return errors.New("provider base URL must include a host")
	}
	host := u.Hostname()
	if host == "" {
		return errors.New("provider base URL must include a host")
	}
	portText := u.Port()
	if portText == "" {
		return errors.New("provider base URL must include an explicit port")
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("provider base URL has invalid port %q", portText)
	}
	if !isLoopbackHost(host) {
		return fmt.Errorf("provider host %q is not loopback", host)
	}
	return nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	return ip.IsLoopback()
}
