package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type AuditEvent struct {
	TS     string         `json:"ts"`
	Action string         `json:"action"`
	Actor  string         `json:"actor"`
	Meta   map[string]any `json:"meta,omitempty"`
	Prev   string         `json:"prev"`
	Hash   string         `json:"hash"`
}

// ErrAuditTampered marks an audit chain whose stored hashes do not verify.
var ErrAuditTampered = errors.New("audit chain verification failed")

type AuditLog struct {
	Path string

	mu sync.Mutex
}

func NewAuditLog(dir string) (*AuditLog, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &AuditLog{Path: filepath.Join(dir, "audit.jsonl")}, nil
}

// Append writes one hash-chained event. The previous hash is derived by
// re-verifying the existing chain (not by trusting the stored Hash field), so a
// tampered or forked log fails closed instead of extending unverifiable state.
func (a *AuditLog) Append(action, actor string, meta map[string]any) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	prev, err := a.lastHash()
	if err != nil {
		return err
	}
	e := AuditEvent{
		TS:     time.Now().UTC().Format(time.RFC3339Nano),
		Action: action,
		Actor:  actor,
		Meta:   meta,
		Prev:   prev,
	}
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(b)
	e.Hash = hex.EncodeToString(sum[:])
	b, err = json.Marshal(e)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(a.Path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(b, '\n'))
	return err
}

// Verify recomputes the hash chain over the stored events and reports the
// first line (1-based) that does not verify. A line number of 0 with a nil
// error means the chain is intact. Tampering is reported with an error
// wrapping ErrAuditTampered.
func (a *AuditLog) Verify() (int, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	events, err := a.readEvents()
	if err != nil {
		return 0, err
	}
	prev := ""
	for i, e := range events {
		if e.Prev != prev {
			return i + 1, fmt.Errorf("audit line %d: prev hash mismatch: %w", i+1, ErrAuditTampered)
		}
		want, err := eventHash(e)
		if err != nil {
			return i + 1, err
		}
		if want != e.Hash {
			return i + 1, fmt.Errorf("audit line %d: hash mismatch: %w", i+1, ErrAuditTampered)
		}
		prev = e.Hash
	}
	return 0, nil
}

// lastHash returns the last verified hash. It re-verifies the whole chain so
// Append never extends a tampered log from an attacker-controlled Hash field.
func (a *AuditLog) lastHash() (string, error) {
	events, err := a.readEvents()
	if err != nil {
		return "", err
	}
	prev := ""
	for i, e := range events {
		if e.Prev != prev {
			return "", fmt.Errorf("audit line %d: prev hash mismatch: %w", i+1, ErrAuditTampered)
		}
		want, err := eventHash(e)
		if err != nil {
			return "", err
		}
		if want != e.Hash {
			return "", fmt.Errorf("audit line %d: hash mismatch: %w", i+1, ErrAuditTampered)
		}
		prev = e.Hash
	}
	return prev, nil
}

func (a *AuditLog) readEvents() ([]AuditEvent, error) {
	b, err := os.ReadFile(a.Path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	lines := splitLines(string(b))
	events := make([]AuditEvent, 0, len(lines))
	for i, line := range lines {
		var e AuditEvent
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			return nil, fmt.Errorf("decode audit line %d: %w", i+1, err)
		}
		events = append(events, e)
	}
	return events, nil
}

// eventHash recomputes the chain hash for an event exactly as Append did: the
// canonical JSON of the event with an empty Hash field.
func eventHash(e AuditEvent) (string, error) {
	blank := e
	blank.Hash = ""
	payload, err := json.Marshal(blank)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:]), nil
}

func splitLines(s string) []string {
	res := make([]string, 0, 8)
	cur := ""
	for _, r := range s {
		if r == '\n' {
			if cur != "" {
				res = append(res, cur)
			}
			cur = ""
			continue
		}
		cur += string(r)
	}
	if cur != "" {
		res = append(res, cur)
	}
	return res
}
