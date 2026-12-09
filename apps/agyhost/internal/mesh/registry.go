// Package mesh provides the loopback-only endpoint registry used by Magpie
// and TaskOS discovery. It deliberately contains no dialing or listener code.
//
// Safety posture:
//   - endpoints must be literal loopback addresses with a concrete TCP port;
//   - entries expire according to their TTL and are never resurrected by reads;
//   - persisted writes are fail-closed: mutations disabled, Tier0 or explicit
//     dry-run confirmation, and an audit identifier are required.
package mesh

import (
	"errors"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	DefaultMaxEntries       = 64
	DefaultMaxNameBytes     = 64
	DefaultMaxEndpointBytes = 128

	// Short aliases keep the limit names convenient for callers.
	MaxRegistryEntries  = DefaultMaxEntries
	MaxEntriesDefault   = DefaultMaxEntries
	DefaultRegistrySize = DefaultMaxEntries
	MaxNameLength       = DefaultMaxNameBytes
	MaxNameBytes        = DefaultMaxNameBytes
	MaxEndpointLength   = DefaultMaxEndpointBytes
	MaxEndpointBytes    = DefaultMaxEndpointBytes
	MaxPayloadBytes     = 16 * 1024
)

var (
	ErrInvalidName     = errors.New("invalid registry name")
	ErrInvalidEndpoint = errors.New("invalid loopback endpoint")
	ErrRegistryFull    = errors.New("mesh registry is full")
	ErrPayloadTooLarge = errors.New("mesh registry payload is too large")
)

// Options configures the registry payload limits and default TTL.
// Zero values use defaults; a zero TTL disables expiry.
type Options struct {
	MaxEntries       int
	MaxNameBytes     int
	MaxEndpointBytes int
	TTL              time.Duration
}

// Config is an alias retained for callers that use configuration terminology.
type Config = Options

// entry is the in-memory representation of one registry record.
type entry struct {
	endpoint string
	created  time.Time
	expires  time.Time // zero means no expiry
}

func (e entry) expired(now time.Time) bool {
	return !e.expires.IsZero() && !now.Before(e.expires)
}

// Registry is a bounded, concurrency-safe, loopback-only endpoint registry.
// The zero value is ready for use and uses the package defaults.
type Registry struct {
	mu sync.RWMutex

	entries map[string]entry
	ttl     time.Duration

	MaxEntries       int
	MaxNameBytes     int
	MaxEndpointBytes int
}

var defaultRegistry = NewRegistry()

// NewRegistry creates an empty registry. It accepts no arguments for the
// common case, or one Options value or an integer entry limit.
func NewRegistry(options ...any) *Registry {
	r := &Registry{
		entries:          make(map[string]entry),
		MaxEntries:       DefaultMaxEntries,
		MaxNameBytes:     DefaultMaxNameBytes,
		MaxEndpointBytes: DefaultMaxEndpointBytes,
	}
	if len(options) == 0 {
		return r
	}

	switch v := options[0].(type) {
	case Options:
		applyOptions(r, v)
	case *Options:
		if v != nil {
			applyOptions(r, *v)
		}
	case int:
		if v > 0 {
			r.MaxEntries = v
		}
	case time.Duration:
		if v > 0 {
			r.ttl = v
		}
	}
	return r
}

func applyOptions(r *Registry, o Options) {
	if o.MaxEntries > 0 {
		r.MaxEntries = o.MaxEntries
	}
	if o.MaxNameBytes > 0 {
		r.MaxNameBytes = o.MaxNameBytes
	}
	if o.MaxEndpointBytes > 0 {
		r.MaxEndpointBytes = o.MaxEndpointBytes
	}
	if o.TTL > 0 {
		r.ttl = o.TTL
	}
}

// NewRegistryWithLimits creates a registry with explicit limits.
func NewRegistryWithLimits(maxEntries, maxNameBytes, maxEndpointBytes int) *Registry {
	return NewRegistry(Options{
		MaxEntries:       maxEntries,
		MaxNameBytes:     maxNameBytes,
		MaxEndpointBytes: maxEndpointBytes,
	})
}

// NewRegistryWithMaxEntries creates a registry with an explicit entry limit.
func NewRegistryWithMaxEntries(maxEntries int) *Registry {
	return NewRegistry(maxEntries)
}

// IsLoopbackEndpoint reports whether endpoint is an exact host:port IPv4 or
// IPv6 loopback endpoint with a concrete TCP port in the range 1-65535.
func IsLoopbackEndpoint(endpoint string) bool {
	return IsLoopbackEndpointWithLimit(endpoint, DefaultMaxEndpointBytes)
}

// IsLoopbackEndpointWithLimit is the bounded form used by Registry. It is
// exported for callers that need an explicit endpoint payload limit.
func IsLoopbackEndpointWithLimit(endpoint string, maxBytes int) bool {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxEndpointBytes
	}
	if endpoint == "" || len(endpoint) > maxBytes {
		return false
	}
	if strings.TrimSpace(endpoint) != endpoint {
		return false
	}
	for _, c := range endpoint {
		if c < 0x21 || c > 0x7e {
			return false
		}
	}

	host, portText, err := net.SplitHostPort(endpoint)
	if err != nil || host == "" || portText == "" {
		return false
	}
	if strings.TrimSpace(portText) != portText {
		return false
	}
	for i := 0; i < len(portText); i++ {
		if portText[i] < '0' || portText[i] > '9' {
			return false
		}
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return false
	}

	ip := net.ParseIP(host)
	if ip == nil || ip.IsUnspecified() {
		return false
	}

	if strings.Contains(host, ":") {
		// Only the IPv6 loopback address is accepted; IPv4-mapped loopback and
		// wildcard IPv6 forms are not aliases for ::1.
		return ip.Equal(net.IPv6loopback) && ip.To4() == nil
	}

	ipv4 := ip.To4()
	return ipv4 != nil && ipv4[0] == 127
}

func validName(name string, maxBytes int) bool {
	if name == "" || len(name) > maxBytes {
		return false
	}
	if strings.TrimSpace(name) != name {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' {
			continue
		}
		return false
	}
	return true
}

// validate checks the name and endpoint against the configured bounds.
func (r *Registry) validate(name, endpoint string) error {
	maxName := r.effectiveMaxNameBytes()
	maxEndpoint := r.effectiveMaxEndpointBytes()

	if len(name) > maxName {
		return fmt.Errorf("%w: name exceeds %d bytes", ErrPayloadTooLarge, maxName)
	}
	if !validName(name, maxName) {
		return ErrInvalidName
	}
	if len(endpoint) > maxEndpoint {
		return fmt.Errorf("%w: endpoint exceeds %d bytes", ErrPayloadTooLarge, maxEndpoint)
	}
	if !IsLoopbackEndpointWithLimit(endpoint, maxEndpoint) {
		return ErrInvalidEndpoint
	}
	return nil
}

// Add registers name at endpoint using the registry's default TTL.
// Updating an existing name is allowed and does not consume another slot.
func (r *Registry) Add(name string, endpoint string) error {
	return r.AddWithTTL(name, endpoint, r.effectiveTTL())
}

// AddWithTTL registers name at endpoint. A ttl of zero means no expiry.
// A negative ttl is rejected.
func (r *Registry) AddWithTTL(name string, endpoint string, ttl time.Duration) error {
	if r == nil {
		return errors.New("nil mesh registry")
	}
	if ttl < 0 {
		return fmt.Errorf("%w: negative ttl", ErrInvalidEndpoint)
	}
	if err := r.validate(name, endpoint); err != nil {
		return err
	}

	now := time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.entries == nil {
		r.entries = make(map[string]entry)
	}
	if _, exists := r.entries[name]; !exists && len(r.entries) >= r.effectiveMaxEntries() {
		return ErrRegistryFull
	}
	rec := entry{endpoint: endpoint, created: now}
	if ttl > 0 {
		rec.expires = now.Add(ttl)
	}
	r.entries[name] = rec
	return nil
}

// RegisterLoopback validates and registers a name and endpoint in this registry.
func (r *Registry) RegisterLoopback(name string, endpoint string) error {
	return r.Add(name, endpoint)
}

// Remove deletes name from the registry. It reports whether an entry existed.
func (r *Registry) Remove(name string) bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.entries[name]; !ok {
		return false
	}
	delete(r.entries, name)
	return true
}

// Endpoints returns a bounded, deterministic copy of all non-expired endpoint
// strings. It never exposes the registry's internal backing storage.
func (r *Registry) Endpoints() []string {
	if r == nil {
		return []string{}
	}
	r.pruneExpired()

	r.mu.RLock()
	defer r.mu.RUnlock()
	if len(r.entries) == 0 {
		return []string{}
	}

	names := make([]string, 0, len(r.entries))
	for name := range r.entries {
		names = append(names, name)
	}
	sort.Strings(names)

	result := make([]string, 0, len(names))
	for _, name := range names {
		result = append(result, r.entries[name].endpoint)
	}
	return result
}

// Get returns a copy of the endpoint registered for name. Expired entries are
// treated as absent and are removed.
func (r *Registry) Get(name string) (string, bool) {
	if r == nil {
		return "", false
	}
	now := time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok := r.entries[name]
	if !ok {
		return "", false
	}
	if rec.expired(now) {
		delete(r.entries, name)
		return "", false
	}
	return rec.endpoint, true
}

// Len reports the number of non-expired registered names.
func (r *Registry) Len() int {
	if r == nil {
		return 0
	}
	r.pruneExpired()
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.entries)
}

// Snapshot returns a new read-only-by-convention map copy. Callers may mutate
// the returned map without changing the registry.
func (r *Registry) Snapshot() map[string]string {
	if r == nil {
		return map[string]string{}
	}
	r.pruneExpired()
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make(map[string]string, len(r.entries))
	for name, rec := range r.entries {
		result[name] = rec.endpoint
	}
	return result
}

// TTL returns the registry default TTL (zero disables expiry).
func (r *Registry) TTL() time.Duration {
	return r.effectiveTTL()
}

// SetTTL sets the default TTL used for subsequently added entries.
func (r *Registry) SetTTL(ttl time.Duration) {
	if ttl < 0 {
		ttl = 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ttl = ttl
}

// Entries returns the non-expired entries including TTL metadata.
func (r *Registry) Entries() map[string]TTLEntry {
	if r == nil {
		return map[string]TTLEntry{}
	}
	r.pruneExpired()
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make(map[string]TTLEntry, len(r.entries))
	for name, rec := range r.entries {
		result[name] = TTLEntry{
			Endpoint: rec.endpoint,
			Created:  rec.created,
			Expires:  rec.expires,
		}
	}
	return result
}

// PruneExpired removes expired entries and reports how many were removed.
func (r *Registry) PruneExpired() int {
	if r == nil {
		return 0
	}
	now := time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	removed := 0
	for name, rec := range r.entries {
		if rec.expired(now) {
			delete(r.entries, name)
			removed++
		}
	}
	return removed
}

func (r *Registry) pruneExpired() {
	if r == nil {
		return
	}
	now := time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	for name, rec := range r.entries {
		if rec.expired(now) {
			delete(r.entries, name)
		}
	}
}

func (r *Registry) effectiveMaxEntries() int {
	if r == nil {
		return DefaultMaxEntries
	}
	if r.MaxEntries <= 0 {
		return DefaultMaxEntries
	}
	return r.MaxEntries
}

func (r *Registry) effectiveMaxNameBytes() int {
	if r == nil {
		return DefaultMaxNameBytes
	}
	if r.MaxNameBytes <= 0 {
		return DefaultMaxNameBytes
	}
	return r.MaxNameBytes
}

func (r *Registry) effectiveMaxEndpointBytes() int {
	if r == nil {
		return DefaultMaxEndpointBytes
	}
	if r.MaxEndpointBytes <= 0 {
		return DefaultMaxEndpointBytes
	}
	return r.MaxEndpointBytes
}

func (r *Registry) effectiveTTL() time.Duration {
	if r == nil {
		return 0
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.ttl
}

// RegisterLoopback validates and registers through the package default registry.
// It also provides package-level access for the Magpie and TaskOS callers.
func RegisterLoopback(name string, endpoint string) error {
	return defaultRegistry.RegisterLoopback(name, endpoint)
}

// DefaultRegistry exposes the package default snapshot registry. Mutations
// should use RegisterLoopback; callers receive normal Registry methods.
func DefaultRegistry() *Registry {
	return defaultRegistry
}
