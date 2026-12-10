package security

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestReplayStoreErrReportsStoreFailure(t *testing.T) {
	dir := t.TempDir()
	stateDir := filepath.Join(dir, "state")
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "replay.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := NewReplayStore(filepath.Join(stateDir, "replay.json"))
	if store.Err() == nil {
		t.Fatal("expected the corrupt store to report an error")
	}
	err := store.CheckAndMark("nonce-1234567890abcdef")
	if err == nil {
		t.Fatal("expected CheckAndMark to fail closed on a corrupt store")
	}
	if IsReplay(err) {
		t.Fatalf("a store failure must not be reported as a nonce replay: %v", err)
	}
	if store.Err() == nil {
		t.Fatal("expected the sticky store error to remain visible")
	}
}

func TestReplayStoreIsReplayDistinguishesReplay(t *testing.T) {
	dir := t.TempDir()
	store := NewReplayStore(filepath.Join(dir, "state", "replay.json"))
	if err := store.CheckAndMark("nonce-1234567890abcdef"); err != nil {
		t.Fatal(err)
	}
	err := store.CheckAndMark("nonce-1234567890abcdef")
	if err == nil {
		t.Fatal("expected replay rejection")
	}
	if !IsReplay(err) {
		t.Fatalf("expected a genuine replay to be reported as ErrReplay, got %v", err)
	}
	if store.Err() != nil {
		t.Fatalf("a genuine replay must not poison the store error: %v", store.Err())
	}
}

func TestReplayStoreRemovePersistsDurably(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state", "replay.json")
	store := NewReplayStore(path)
	if err := store.CheckAndMark("nonce-1234567890abcdef"); err != nil {
		t.Fatal(err)
	}
	store.Remove("nonce-1234567890abcdef")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected the durable state file to survive removal: %v", err)
	}
	// A fresh store over the same file must not see the removed nonce.
	reloaded := NewReplayStore(path)
	if reloaded.Contains("nonce-1234567890abcdef") {
		t.Fatal("removed nonce must not be resurrected after restart")
	}
	if reloaded.Err() != nil {
		t.Fatalf("unexpected store error: %v", reloaded.Err())
	}
}

func TestReplayStoreErrIsNilOnHealthyStore(t *testing.T) {
	dir := t.TempDir()
	store := NewReplayStore(filepath.Join(dir, "state", "replay.json"))
	if err := store.CheckAndMark("nonce-1234567890abcdef"); err != nil {
		t.Fatal(err)
	}
	if store.Err() != nil {
		t.Fatalf("expected no error on a healthy store, got %v", store.Err())
	}
	if errors.Is(store.Err(), ErrReplay) {
		t.Fatal("a healthy store must not report a replay error")
	}
}
