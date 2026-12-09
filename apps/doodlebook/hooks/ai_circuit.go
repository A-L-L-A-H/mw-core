package hooks

import (
	"math"
	"sync"
	"time"
)

// CircuitSnapshot captures health metrics for a single upstream account.
type CircuitSnapshot struct {
	AccountKey    string `json:"accountKey"`
	State         string `json:"state"`
	Failures      int    `json:"failures"`
	CooldownUntil int64  `json:"cooldownUntil"`
	EwmaLatencyMs *int64 `json:"ewmaLatencyMs"`
	LastStatus    *int   `json:"lastStatus"`
}

type circuitEntry struct {
	failures      int
	cooldownUntil int64
	ewmaLatencyMs *int64
	lastStatus    *int
}

// AICircuitBreaker implements thread-safe per-account exponential cooldown & EWMA latency.
type AICircuitBreaker struct {
	mu      sync.RWMutex
	entries map[string]circuitEntry
	baseMs  int64
	maxMs   int64
}

// NewAICircuitBreaker creates a breaker with default 5s..300s backoff.
func NewAICircuitBreaker(baseMs, maxMs int64) *AICircuitBreaker {
	if baseMs <= 0 {
		baseMs = 5000
	}
	if maxMs <= 0 {
		maxMs = 300000
	}
	return &AICircuitBreaker{entries: map[string]circuitEntry{}, baseMs: baseMs, maxMs: maxMs}
}

// IsAvailable reports whether the upstream account can accept requests now.
func (cb *AICircuitBreaker) IsAvailable(key string) bool {
	now := time.Now().UnixMilli()
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	e, ok := cb.entries[key]
	if !ok {
		return true
	}
	return now >= e.cooldownUntil
}

// RecordSuccess resets failure backoff and updates EWMA latency.
func (cb *AICircuitBreaker) RecordSuccess(key string, latencyMs int64) {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	prev := cb.entries[key]
	ewma := latencyMs
	if prev.ewmaLatencyMs != nil {
		ewma = int64(math.Round(float64(*prev.ewmaLatencyMs)*0.7 + float64(latencyMs)*0.3))
	}
	status := 200
	cb.entries[key] = circuitEntry{
		failures:      0,
		cooldownUntil: 0,
		ewmaLatencyMs: &ewma,
		lastStatus:    &status,
	}
}

// RecordFailure increments failures and opens the circuit with exponential cooldown.
func (cb *AICircuitBreaker) RecordFailure(key string, statusCode int) {
	now := time.Now().UnixMilli()
	cb.mu.Lock()
	defer cb.mu.Unlock()
	prev := cb.entries[key]
	failures := prev.failures + 1

	var cooldownMs int64
	if statusCode == 401 || statusCode == 403 {
		cooldownMs = cb.maxMs
	} else if statusCode == 429 {
		cooldownMs = minInt64(cb.maxMs, cb.baseMs*int64(math.Pow(2, float64(failures))))
	} else {
		cooldownMs = minInt64(cb.maxMs, cb.baseMs*int64(math.Pow(2, float64(failures-1))))
	}
	var statusPtr *int
	if statusCode > 0 {
		s := statusCode
		statusPtr = &s
	}
	cb.entries[key] = circuitEntry{
		failures:      failures,
		cooldownUntil: now + cooldownMs,
		ewmaLatencyMs: prev.ewmaLatencyMs,
		lastStatus:    statusPtr,
	}
}

// Snapshot returns redacted health status for an upstream account.
func (cb *AICircuitBreaker) Snapshot(key string) CircuitSnapshot {
	now := time.Now().UnixMilli()
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	e, ok := cb.entries[key]
	if !ok {
		return CircuitSnapshot{AccountKey: key, State: "closed"}
	}
	state := "closed"
	if now < e.cooldownUntil {
		state = "open"
	}
	return CircuitSnapshot{
		AccountKey:    key,
		State:         state,
		Failures:      e.failures,
		CooldownUntil: e.cooldownUntil,
		EwmaLatencyMs: e.ewmaLatencyMs,
		LastStatus:    e.lastStatus,
	}
}

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}
