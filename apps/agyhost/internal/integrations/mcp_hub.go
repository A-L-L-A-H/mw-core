package integrations

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// MCPHub provides a unified MCP interface over local adapters.
type MCPHub struct {
	registry          *AdapterRegistry
	capabilitiesCache map[string]Capabilities
	cacheMu           sync.RWMutex
	cacheTTL          time.Duration
	lastUpdate        time.Time
}

// NewMCPHub creates a new MCP hub.
func NewMCPHub(registry *AdapterRegistry) *MCPHub {
	if registry == nil {
		registry = NewAdapterRegistry()
	}
	return &MCPHub{
		registry:          registry,
		capabilitiesCache: make(map[string]Capabilities),
		cacheTTL:          30 * time.Second,
	}
}

// Registry exposes the underlying adapter registry.
func (h *MCPHub) Registry() *AdapterRegistry { return h.registry }

// RefreshCapabilities refreshes the capabilities cache from all adapters.
func (h *MCPHub) RefreshCapabilities(ctx context.Context) error {
	h.cacheMu.Lock()
	defer h.cacheMu.Unlock()

	caps := h.registry.MCPCapabilities(ctx)
	for name, cap := range caps {
		h.capabilitiesCache[name] = cap
	}
	h.lastUpdate = time.Now()
	return nil
}

// GetCapabilities returns cached capabilities for an adapter.
func (h *MCPHub) GetCapabilities(name string) (Capabilities, bool) {
	h.cacheMu.RLock()
	defer h.cacheMu.RUnlock()

	cap, ok := h.capabilitiesCache[name]
	return cap, ok
}

// ListAllCapabilities returns all cached capabilities.
func (h *MCPHub) ListAllCapabilities() map[string]Capabilities {
	h.cacheMu.RLock()
	defer h.cacheMu.RUnlock()

	result := make(map[string]Capabilities, len(h.capabilitiesCache))
	for k, v := range h.capabilitiesCache {
		result[k] = v
	}
	return result
}

// LastUpdate returns the timestamp of the last capability refresh.
func (h *MCPHub) LastUpdate() time.Time {
	h.cacheMu.RLock()
	defer h.cacheMu.RUnlock()
	return h.lastUpdate
}

// ShouldRefresh returns true if the cache should be refreshed.
func (h *MCPHub) ShouldRefresh() bool {
	h.cacheMu.RLock()
	defer h.cacheMu.RUnlock()

	return time.Since(h.lastUpdate) > h.cacheTTL
}

// MCPHandler provides HTTP handlers for MCP endpoints.
type MCPHandler struct {
	hub *MCPHub
}

// NewMCPHandler creates an MCP HTTP handler.
func NewMCPHandler(hub *MCPHub) *MCPHandler {
	return &MCPHandler{hub: hub}
}

// HandleCapabilities lists all cached adapter capabilities.
func (h *MCPHandler) HandleCapabilities(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"capabilities": h.hub.ListAllCapabilities(),
		"updated":      h.hub.LastUpdate(),
	})
}

// HandleAdapterCapabilities returns capabilities for one adapter.
func (h *MCPHandler) HandleAdapterCapabilities(w http.ResponseWriter, r *http.Request) {
	adapterName := r.URL.Query().Get("adapter")
	if adapterName == "" {
		http.Error(w, "adapter query parameter required", http.StatusBadRequest)
		return
	}

	cap, ok := h.hub.GetCapabilities(adapterName)
	if !ok {
		http.Error(w, "adapter not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(cap)
}

// HandleRefresh re-probes every local adapter.
func (h *MCPHandler) HandleRefresh(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if err := h.hub.RefreshCapabilities(ctx); err != nil {
		http.Error(w, fmt.Sprintf("refresh failed: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "refreshed",
		"updated": h.hub.LastUpdate(),
	})
}

// WellKnownCapabilities returns the static capabilities document for
// /.well-known/agy-capabilities.
func WellKnownCapabilities() map[string]any {
	return map[string]any{
		"name":    "agy-host",
		"version": "0.1.0",
		"posture": "local-first-read-only",
		"capabilities": []map[string]string{
			{"name": "doctor", "tier": "0"},
			{"name": "discovery.list", "tier": "0"},
			{"name": "taskos.snapshot", "tier": "0"},
			{"name": "host.status", "tier": "0"},
			{"name": "kill-switch", "tier": "1"},
			{"name": "integrations.list", "tier": "0"},
			{"name": "integrations.capabilities", "tier": "0"},
			{"name": "integrations.refresh", "tier": "1"},
			{"name": "sweeper.audit", "tier": "0"},
			{"name": "sweeper.empire", "tier": "0"},
			{"name": "sweeper.clean", "tier": "2"},
		},
	}
}
