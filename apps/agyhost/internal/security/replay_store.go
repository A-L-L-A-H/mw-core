package security

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const replayStateVersion = 1

// ErrReplay is the sentinel returned when a nonce has already been consumed.
// It is deliberately distinct from a store I/O or corruption failure so that
// callers can map a genuine replay to a client error (403) while mapping a
// store failure to a fail-closed server error (5xx). Never treat an unknown
// error as a replay: an unreadable store means the nonce history is unknown,
// which must fail closed.
var ErrReplay = errors.New("token nonce replay detected")

// IsReplay reports whether err represents a genuine nonce replay rather than
// a replay-store failure.
func IsReplay(err error) bool { return errors.Is(err, ErrReplay) }

type replayState struct {
	Version int                  `json:"version"`
	Seen    map[string]time.Time `json:"seen"`
}

// ReplayStore is a concurrency-safe nonce replay-state store. When configured
// with a durable path, state is loaded at construction and committed to disk
// before a nonce is accepted.
type ReplayStore struct {
	mu         sync.Mutex
	seen       map[string]time.Time
	defaultTTL time.Duration
	path       string
	err        error
	loaded     bool
}

// ReplayStorePath selects the durable JSON state file used by NewReplayStore.
type ReplayStorePath string

// NewReplayStore accepts the legacy duration/int TTL options and an optional
// ReplayStorePath (or plain string path) for durable state.
func NewReplayStore(options ...any) *ReplayStore {
	ttl := MaxTokenLifetime
	var path string
	for _, option := range options {
		switch value := option.(type) {
		case ReplayStorePath:
			path = string(value)
		case string:
			path = value
		case time.Duration:
			if value > 0 {
				ttl = value
			}
		case int:
			if value > 0 {
				ttl = time.Duration(value) * time.Second
			}
		case int64:
			if value > 0 {
				ttl = time.Duration(value)
			}
		}
	}
	store := &ReplayStore{seen: make(map[string]time.Time), defaultTTL: ttl, path: path}
	if path != "" {
		if err := store.loadLocked(); err != nil {
			store.err = err
		}
	}
	return store
}

func (s *ReplayStore) ensureInitialized() {
	if s.seen == nil {
		s.seen = make(map[string]time.Time)
	}
	if s.defaultTTL <= 0 {
		s.defaultTTL = MaxTokenLifetime
	}
}

func replayNonceKey(nonce string) (string, error) {
	if nonce == "" {
		return "", errors.New("empty replay nonce")
	}
	if len(nonce) > 1024 {
		return "", errors.New("replay nonce too large")
	}
	if !validNonce(nonce) {
		return "", errors.New("invalid replay nonce")
	}
	return nonce, nil
}

func validateReplayEvidence(expires, now time.Time) error {
	if expires.IsZero() {
		return errors.New("missing replay expiry")
	}
	if expires.Before(now) || expires.Equal(now) {
		return errors.New("replay nonce expiry is not in the future")
	}
	if expires.After(now.Add(MaxTokenLifetime)) {
		return errors.New("replay nonce expiry is too far in the future")
	}
	return nil
}

func (s *ReplayStore) failLocked(err error) error {
	if s.err == nil {
		s.err = err
	}
	return s.err
}

func (s *ReplayStore) loadLocked() error {
	if s.loaded {
		return nil
	}
	contents, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		s.loaded = true
		return nil
	}
	if err != nil {
		return fmt.Errorf("read replay state: %w", err)
	}
	var state replayState
	decoder := json.NewDecoder(strings.NewReader(string(contents)))
	if err := decoder.Decode(&state); err != nil {
		return fmt.Errorf("decode replay state: %w", err)
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err == nil {
		return errors.New("decode replay state: trailing data")
	} else if !errors.Is(err, io.EOF) {
		return fmt.Errorf("decode replay state: %w", err)
	}
	if state.Version != replayStateVersion {
		return fmt.Errorf("unsupported replay state version %d", state.Version)
	}
	if state.Seen == nil {
		return errors.New("invalid replay state: missing seen map")
	}
	cleaned := make(map[string]time.Time, len(state.Seen))
	for nonce, expires := range state.Seen {
		if _, err := replayNonceKey(nonce); err != nil {
			return fmt.Errorf("invalid replay state nonce: %w", err)
		}
		if expires.IsZero() {
			return errors.New("invalid replay state: zero expiry")
		}
		cleaned[nonce] = expires.UTC()
	}
	s.seen = cleaned
	s.loaded = true
	return nil
}

func (s *ReplayStore) persistLocked() error {
	if s.path == "" {
		return nil
	}
	if err := s.loadLocked(); err != nil {
		return err
	}
	state := replayState{Version: replayStateVersion, Seen: s.seen}
	contents, err := json.Marshal(state)
	if err != nil {
		return fmt.Errorf("encode replay state: %w", err)
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create replay state directory: %w", err)
	}
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return fmt.Errorf("create replay temp name: %w", err)
	}
	tmp := s.path + ".tmp-" + hex.EncodeToString(random)
	file, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("create replay temp file: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = file.Close()
			_ = os.Remove(tmp)
		}
	}()
	if _, err := file.Write(contents); err != nil {
		return fmt.Errorf("write replay state: %w", err)
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("sync replay state: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close replay state: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return fmt.Errorf("commit replay state: %w", err)
	}
	committed = true
	return nil
}

func (s *ReplayStore) pruneLocked(now time.Time) bool {
	changed := false
	for nonce, expires := range s.seen {
		if !expires.After(now) {
			delete(s.seen, nonce)
			changed = true
		}
	}
	return changed
}

func (s *ReplayStore) Prune(nowValues ...time.Time) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureInitialized()
	now := time.Now().UTC()
	if len(nowValues) > 0 && !nowValues[0].IsZero() {
		now = nowValues[0].UTC()
	}
	removed := 0
	for nonce, expires := range s.seen {
		if !expires.After(now) {
			delete(s.seen, nonce)
			removed++
		}
	}
	if removed > 0 && s.path != "" && s.err == nil {
		if err := s.persistLocked(); err != nil {
			s.failLocked(err)
		}
	}
	return removed
}

func (s *ReplayStore) Contains(nonce string, nowValues ...time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureInitialized()
	if s.err != nil {
		return true
	}
	if s.path != "" {
		if err := s.loadLocked(); err != nil {
			s.failLocked(err)
			return true
		}
	}
	now := time.Now().UTC()
	if len(nowValues) > 0 && !nowValues[0].IsZero() {
		now = nowValues[0].UTC()
	}
	if s.pruneLocked(now) && s.path != "" {
		if err := s.persistLocked(); err != nil {
			s.failLocked(err)
			return true
		}
	}
	expires, ok := s.seen[nonce]
	return ok && expires.After(now)
}

func (s *ReplayStore) Check(nonce string, nowValues ...time.Time) bool {
	return s.Contains(nonce, nowValues...)
}

func (s *ReplayStore) IsReplayed(nonce string, nowValues ...time.Time) bool {
	return s.Contains(nonce, nowValues...)
}

func (s *ReplayStore) Has(nonce string, nowValues ...time.Time) bool {
	return s.Contains(nonce, nowValues...)
}

func (s *ReplayStore) IsReplay(nonce string, nowValues ...time.Time) bool {
	return s.Contains(nonce, nowValues...)
}

func (s *ReplayStore) Seen(nonce string, nowValues ...time.Time) bool {
	return s.Contains(nonce, nowValues...)
}

func (s *ReplayStore) Mark(nonce string, expiresAtValues ...time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureInitialized()
	if s.err != nil {
		return s.err
	}
	key, err := replayNonceKey(nonce)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	expires := now.Add(s.defaultTTL)
	if len(expiresAtValues) > 0 && !expiresAtValues[0].IsZero() {
		expires = expiresAtValues[0].UTC()
	}
	if err := validateReplayEvidence(expires, now); err != nil {
		return err
	}
	previous, existed := s.seen[key]
	s.seen[key] = expires
	if s.path != "" {
		if err := s.persistLocked(); err != nil {
			if existed {
				s.seen[key] = previous
			} else {
				delete(s.seen, key)
			}
			return s.failLocked(err)
		}
	}
	return nil
}

func (s *ReplayStore) Add(nonce string, expiresAtValues ...time.Time) error {
	return s.Mark(nonce, expiresAtValues...)
}

func (s *ReplayStore) Record(nonce string, expiresAtValues ...time.Time) error {
	return s.Mark(nonce, expiresAtValues...)
}

func (s *ReplayStore) CheckAndMark(nonce string, expiresAtValues ...time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureInitialized()
	if s.err != nil {
		return s.err
	}
	key, err := replayNonceKey(nonce)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	expires := now.Add(s.defaultTTL)
	if len(expiresAtValues) > 0 && !expiresAtValues[0].IsZero() {
		expires = expiresAtValues[0].UTC()
	}
	if err := validateReplayEvidence(expires, now); err != nil {
		return err
	}
	if s.path != "" {
		if err := s.loadLocked(); err != nil {
			return s.failLocked(err)
		}
	}
	s.pruneLocked(now)
	if _, exists := s.seen[key]; exists {
		return ErrReplay
	}
	s.seen[key] = expires
	if s.path != "" {
		if err := s.persistLocked(); err != nil {
			delete(s.seen, key)
			return s.failLocked(err)
		}
	}
	return nil
}

func (s *ReplayStore) CheckAndAdd(nonce string, expiresAtValues ...time.Time) error {
	return s.CheckAndMark(nonce, expiresAtValues...)
}

func (s *ReplayStore) RecordIfFresh(nonce string, expiresAtValues ...time.Time) error {
	return s.CheckAndMark(nonce, expiresAtValues...)
}

// Err returns the sticky store failure, if any. A non-nil result means the
// replay state could not be read, parsed, or persisted; the store then fails
// closed and callers must not assume anything about nonce history.
func (s *ReplayStore) Err() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

// Remove deletes a nonce from the in-memory set and persists the change when
// the store is durable, so a removal is never silently resurrected by a
// restart.
func (s *ReplayStore) Remove(nonce string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureInitialized()
	if s.seen != nil {
		delete(s.seen, nonce)
	}
	if s.path != "" && s.err == nil {
		if err := s.persistLocked(); err != nil {
			s.failLocked(err)
		}
	}
}

func (s *ReplayStore) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seen = make(map[string]time.Time)
}

func (s *ReplayStore) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureInitialized()
	now := time.Now().UTC()
	count := 0
	for nonce, expires := range s.seen {
		if !expires.After(now) {
			delete(s.seen, nonce)
		} else {
			count++
		}
	}
	return count
}

func (s *ReplayStore) Size() int { return s.Len() }
