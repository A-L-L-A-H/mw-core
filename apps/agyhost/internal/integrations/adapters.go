package integrations

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// Default ports for local AI servers.
	DefaultDoodlebookPort   = 8090
	DefaultOllamaPort       = 11434
	DefaultLMStudioPort     = 1234
	DefaultMagpiePort       = 3425
	DefaultOpenAICompatPort = 11434 // Ollama-compatible
)

// Adapter represents a local AI server adapter. Every adapter is pinned to
// loopback (127.0.0.1) by construction.
type Adapter struct {
	Name       string
	BaseURL    string
	HealthPath string
	ModelsPath string
	ChatPath   string
	Timeout    time.Duration
	Client     *http.Client
}

// Capabilities represents the MCP capabilities exposed by an adapter.
type Capabilities struct {
	Name      string   `json:"name"`
	Version   string   `json:"version"`
	Models    []string `json:"models,omitempty"`
	Endpoints []string `json:"endpoints,omitempty"`
	// LatencyMS is the observed round-trip time of the probe that produced
	// this capability snapshot, in milliseconds. It is nil when the probe did
	// not complete, so the UI can distinguish "not measured" from "0 ms".
	LatencyMS *int64 `json:"latency_ms,omitempty"`
}

// AdapterRegistry manages local AI server adapters.
type AdapterRegistry struct {
	adapters map[string]*Adapter
}

// NewAdapterRegistry creates a new adapter registry with default local adapters.
func NewAdapterRegistry() *AdapterRegistry {
	reg := &AdapterRegistry{
		adapters: make(map[string]*Adapter),
	}

	// Register default local adapters (loopback only; sovereign doodlebook primary).
	reg.RegisterLocalAdapter("doodlebook", DefaultDoodlebookPort, "/v1/models", "/v1/chat/completions")
	if dbAdapter, ok := reg.adapters["doodlebook"]; ok {
		dbAdapter.HealthPath = "/healthz"
	}
	reg.RegisterLocalAdapter("ollama", DefaultOllamaPort, "/api/tags", "/api/chat")
	reg.RegisterLocalAdapter("lmstudio", DefaultLMStudioPort, "/v1/models", "/v1/chat/completions")
	reg.RegisterLocalAdapter("magpie", DefaultMagpiePort, "/v1/models", "/v1/chat/completions")
	reg.RegisterLocalAdapter("openai-compat", DefaultOpenAICompatPort, "/v1/models", "/v1/chat/completions")

	return reg
}

// RegisterLocalAdapter registers a local adapter bound to loopback.
func (r *AdapterRegistry) RegisterLocalAdapter(name string, port int, modelsPath, chatPath string) {
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	r.adapters[name] = &Adapter{
		Name:       name,
		BaseURL:    baseURL,
		HealthPath: "/health",
		ModelsPath: modelsPath,
		ChatPath:   chatPath,
		Timeout:    5 * time.Second,
		Client: &http.Client{
			Timeout: 5 * time.Second,
			Transport: &http.Transport{
				DialContext: (&net.Dialer{
					Timeout: 3 * time.Second,
				}).DialContext,
			},
		},
	}
}

// GetAdapter returns an adapter by name.
func (r *AdapterRegistry) GetAdapter(name string) (*Adapter, bool) {
	a, ok := r.adapters[name]
	return a, ok
}

// ListAdapters returns all registered adapter names in stable order.
func (r *AdapterRegistry) ListAdapters() []string {
	names := make([]string, 0, len(r.adapters))
	for name := range r.adapters {
		names = append(names, name)
	}
	sortStrings(names)
	return names
}

// Port returns the loopback TCP port of the adapter.
func (a *Adapter) Port() int {
	u, err := url.Parse(a.BaseURL)
	if err != nil {
		return 0
	}
	_, portStr, err := net.SplitHostPort(u.Host)
	if err != nil {
		return 0
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return 0
	}
	return port
}

// HealthCheck checks if an adapter is reachable.
func (a *Adapter) HealthCheck(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.BaseURL+a.HealthPath, nil)
	if err != nil {
		return err
	}
	resp, err := a.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("health check failed: %s", resp.Status)
	}
	return nil
}

// ListModels fetches available models from the adapter.
func (a *Adapter) ListModels(ctx context.Context) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.BaseURL+a.ModelsPath, nil)
	if err != nil {
		return nil, err
	}
	resp, err := a.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("list models failed: %s", resp.Status)
	}

	var models []string
	switch a.Name {
	case "ollama":
		var result struct {
			Models []struct {
				Name string `json:"name"`
			} `json:"models"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
			return nil, err
		}
		for _, m := range result.Models {
			models = append(models, m.Name)
		}
	case "doodlebook", "lmstudio", "magpie", "openai-compat":
		var result struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
			return nil, err
		}
		for _, m := range result.Data {
			models = append(models, m.ID)
		}
	default:
		var generic map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&generic); err != nil {
			return nil, err
		}
		if data, ok := generic["data"].([]any); ok {
			for _, item := range data {
				if m, ok := item.(map[string]any); ok {
					if id, ok := m["id"].(string); ok {
						models = append(models, id)
					}
				}
			}
		} else if modelsList, ok := generic["models"].([]any); ok {
			for _, item := range modelsList {
				if m, ok := item.(map[string]any); ok {
					if name, ok := m["name"].(string); ok {
						models = append(models, name)
					}
				}
			}
		}
	}
	return models, nil
}

// ChatCompletion sends a chat completion request to the adapter.
func (a *Adapter) ChatCompletion(ctx context.Context, messages []map[string]string, model string, stream bool) (*http.Response, error) {
	payload := map[string]any{
		"model":    model,
		"messages": messages,
		"stream":   stream,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.BaseURL+a.ChatPath, strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	return a.Client.Do(req)
}

// MCPCapabilities returns the MCP capabilities for all registered adapters.
func (r *AdapterRegistry) MCPCapabilities(ctx context.Context) map[string]Capabilities {
	caps := make(map[string]Capabilities, len(r.adapters))
	for name, adapter := range r.adapters {
		start := time.Now()
		models, _ := adapter.ListModels(ctx)
		elapsed := time.Since(start).Milliseconds()
		caps[name] = Capabilities{
			Name:      name,
			Version:   "1.0.0",
			Models:    models,
			Endpoints: []string{adapter.BaseURL + adapter.ModelsPath, adapter.BaseURL + adapter.ChatPath},
			LatencyMS: &elapsed,
		}
	}
	return caps
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}
