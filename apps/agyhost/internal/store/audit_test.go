package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func unmarshalEvent(line string, e *AuditEvent) error { return json.Unmarshal([]byte(line), e) }

func marshalEvent(e AuditEvent) (string, error) {
	b, err := json.Marshal(e)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func TestAuditLogVerifyDetectsTamperedChain(t *testing.T) {
	dir := t.TempDir()
	log, err := NewAuditLog(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := log.Append("a", "tester", map[string]any{"n": 1}); err != nil {
		t.Fatal(err)
	}
	if err := log.Append("b", "tester", map[string]any{"n": 2}); err != nil {
		t.Fatal(err)
	}
	line, err := log.Verify()
	if err != nil {
		t.Fatalf("expected intact chain, got line %d err %v", line, err)
	}
	if line != 0 {
		t.Fatalf("expected line 0 for intact chain, got %d", line)
	}

	// Tamper with the second event's payload without updating its hash.
	raw, err := os.ReadFile(log.Path)
	if err != nil {
		t.Fatal(err)
	}
	tampered := strings.Replace(string(raw), `"n":2`, `"n":9`, 1)
	if tampered == string(raw) {
		t.Fatal("expected to tamper with the audit payload")
	}
	if err := os.WriteFile(log.Path, []byte(tampered), 0o600); err != nil {
		t.Fatal(err)
	}

	line, err = log.Verify()
	if err == nil {
		t.Fatal("expected verification failure on tampered chain")
	}
	if !errors.Is(err, ErrAuditTampered) {
		t.Fatalf("expected ErrAuditTampered, got %v", err)
	}
	if line != 2 {
		t.Fatalf("expected failing line 2, got %d", line)
	}
}

func TestAuditLogAppendRefusesToExtendTamperedChain(t *testing.T) {
	dir := t.TempDir()
	log, err := NewAuditLog(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := log.Append("a", "tester", nil); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(log.Path)
	if err != nil {
		t.Fatal(err)
	}
	tampered := strings.Replace(string(raw), `"action":"a"`, `"action":"x"`, 1)
	if tampered == string(raw) {
		t.Fatal("expected to tamper with the audit action")
	}
	if err := os.WriteFile(log.Path, []byte(tampered), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := log.Append("b", "tester", nil); err == nil {
		t.Fatal("Append must refuse to extend a tampered chain")
	} else if !errors.Is(err, ErrAuditTampered) {
		t.Fatalf("expected ErrAuditTampered, got %v", err)
	}
}

func TestAuditLogVerifyDetectsBrokenPrevLink(t *testing.T) {
	dir := t.TempDir()
	log, err := NewAuditLog(dir)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := log.Append("a", "tester", map[string]any{"i": i}); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(log.Path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	// Rewrite the second line's prev field to a bogus value and re-hash it so
	// only the chain linkage is broken, not the per-event hash.
	var ev AuditEvent
	if err := unmarshalEvent(lines[1], &ev); err != nil {
		t.Fatal(err)
	}
	ev.Prev = strings.Repeat("f", 64)
	hash, err := eventHash(ev)
	if err != nil {
		t.Fatal(err)
	}
	ev.Hash = hash
	replaced, err := marshalEvent(ev)
	if err != nil {
		t.Fatal(err)
	}
	lines[1] = replaced
	if err := os.WriteFile(log.Path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	line, err := log.Verify()
	if err == nil {
		t.Fatal("expected broken prev link to fail verification")
	}
	if !errors.Is(err, ErrAuditTampered) {
		t.Fatalf("expected ErrAuditTampered, got %v", err)
	}
	if line != 2 {
		t.Fatalf("expected failing line 2, got %d", line)
	}
}

func TestAuditLogVerifyMissingFileIsClean(t *testing.T) {
	dir := t.TempDir()
	log := &AuditLog{Path: filepath.Join(dir, "missing.jsonl")}
	line, err := log.Verify()
	if err != nil {
		t.Fatalf("expected missing log to verify cleanly, got %v", err)
	}
	if line != 0 {
		t.Fatalf("expected line 0, got %d", line)
	}
}
