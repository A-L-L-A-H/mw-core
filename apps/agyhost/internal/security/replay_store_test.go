package security

import (
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func durableTestNonce(t *testing.T) string {
	t.Helper()
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}

func TestReplayStoreDurableAcquireOnceAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state", "replay.json")
	nonce := durableTestNonce(t)
	expires := time.Now().UTC().Add(time.Hour)

	first := NewReplayStore(ReplayStorePath(path))
	if err := first.CheckAndMark(nonce, expires); err != nil {
		t.Fatalf("first acquire: %v", err)
	}
	if err := first.CheckAndMark(nonce, expires); err == nil {
		t.Fatal("same-process replay accepted")
	}

	restarted := NewReplayStore(ReplayStorePath(path))
	if err := restarted.CheckAndMark(nonce, expires); err == nil {
		t.Fatal("replay across restart accepted")
	}
}

func TestReplayStoreConcurrentAcquireExactlyOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "replay.json")
	nonce := durableTestNonce(t)
	expires := time.Now().UTC().Add(time.Hour)
	store := NewReplayStore(ReplayStorePath(path))

	const workers = 32
	start := make(chan struct{})
	results := make(chan error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results <- store.CheckAndMark(nonce, expires)
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	successes := 0
	for err := range results {
		if err == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("successes = %d, want 1", successes)
	}
}

func TestReplayStoreCorruptStateFailsClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "replay.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"version":`), 0o600); err != nil {
		t.Fatal(err)
	}
	store := NewReplayStore(ReplayStorePath(path))
	if err := store.CheckAndMark(durableTestNonce(t), time.Now().UTC().Add(time.Hour)); err == nil {
		t.Fatal("corrupt state accepted nonce")
	}
	if err := store.CheckAndMark(durableTestNonce(t), time.Now().UTC().Add(time.Hour)); err == nil {
		t.Fatal("failed store accepted nonce after first failure")
	}
}

func TestReplayStoreRejectsExpiredAndFutureEvidence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "replay.json")
	store := NewReplayStore(ReplayStorePath(path))
	now := time.Now().UTC()

	if err := store.CheckAndMark(durableTestNonce(t), now.Add(-time.Second)); err == nil {
		t.Fatal("expired evidence accepted")
	}
	if err := store.CheckAndMark(durableTestNonce(t), now.Add(2*MaxTokenLifetime)); err == nil {
		t.Fatal("future evidence accepted")
	}
	if store.Len() != 0 {
		t.Fatal("invalid evidence mutated replay state")
	}
}

func TestReplayStoreIOFailureDoesNotConsumeNonce(t *testing.T) {
	base := t.TempDir()
	blocking := filepath.Join(base, "blocked")
	if err := os.WriteFile(blocking, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(blocking, "replay.json")
	store := NewReplayStore(ReplayStorePath(path))
	nonce := durableTestNonce(t)
	if err := store.CheckAndMark(nonce, time.Now().UTC().Add(time.Hour)); err == nil {
		t.Fatal("durable write failure accepted nonce")
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("failed durable write left state file")
	}
	if store.Len() != 0 {
		t.Fatal("failed durable write mutated in-memory state")
	}
}

func TestReplayStoreLegacyMemoryModeStillWorks(t *testing.T) {
	store := NewReplayStore(time.Hour)
	nonce := durableTestNonce(t)
	if err := store.CheckAndMark(nonce, time.Now().UTC().Add(time.Hour)); err != nil {
		t.Fatalf("memory acquire: %v", err)
	}
	if err := store.CheckAndMark(nonce, time.Now().UTC().Add(time.Hour)); err == nil {
		t.Fatal("memory replay accepted")
	}
}

func TestVerifyUsesDurableReplayStore(t *testing.T) {
	pub, priv, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	tok, err := Issue("doctor", time.Hour, priv)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "replay.json")
	store := NewReplayStore(ReplayStorePath(path))
	if err := VerifyWithPinnedKey(tok, pub, store); err != nil {
		t.Fatalf("first verify: %v", err)
	}
	restarted := NewReplayStore(ReplayStorePath(path))
	if err := VerifyWithPinnedKey(tok, pub, restarted); err == nil {
		t.Fatal("token replay after restart accepted by Verify")
	}
}

func TestReplayStoreZeroCoverageMethods(t *testing.T) {
	path := filepath.Join(t.TempDir(), "replay.json")
	store := NewReplayStore(ReplayStorePath(path))
	nonce := durableTestNonce(t)
	expires := time.Now().UTC().Add(time.Hour)

	// Contains / Check / IsReplayed / Has / IsReplay / Seen - all should return false for fresh store
	if store.Contains(nonce) {
		t.Fatal("Contains should return false for unknown nonce")
	}
	if store.Check(nonce) {
		t.Fatal("Check should return false for unknown nonce")
	}
	if store.IsReplayed(nonce) {
		t.Fatal("IsReplayed should return false for unknown nonce")
	}
	if store.Has(nonce) {
		t.Fatal("Has should return false for unknown nonce")
	}
	if store.IsReplay(nonce) {
		t.Fatal("IsReplay should return false for unknown nonce")
	}
	if store.Seen(nonce) {
		t.Fatal("Seen should return false for unknown nonce")
	}

	// Mark / Add / Record / CheckAndAdd / RecordIfFresh - should succeed for new nonce
	if err := store.Mark(nonce, expires); err != nil {
		t.Fatalf("Mark failed: %v", err)
	}
	if !store.Contains(nonce) {
		t.Fatal("Mark should make nonce present")
	}

	nonce2 := durableTestNonce(t)
	if err := store.Add(nonce2, expires); err != nil {
		t.Fatalf("Add failed: %v", err)
	}
	if !store.Contains(nonce2) {
		t.Fatal("Add should make nonce present")
	}

	nonce3 := durableTestNonce(t)
	if err := store.Record(nonce3, expires); err != nil {
		t.Fatalf("Record failed: %v", err)
	}
	if !store.Contains(nonce3) {
		t.Fatal("Record should make nonce present")
	}

	nonce4 := durableTestNonce(t)
	if err := store.CheckAndAdd(nonce4, expires); err != nil {
		t.Fatalf("CheckAndAdd failed: %v", err)
	}
	if !store.Contains(nonce4) {
		t.Fatal("CheckAndAdd should make nonce present")
	}

	nonce5 := durableTestNonce(t)
	if err := store.RecordIfFresh(nonce5, expires); err != nil {
		t.Fatalf("RecordIfFresh failed: %v", err)
	}
	if !store.Contains(nonce5) {
		t.Fatal("RecordIfFresh should make nonce present")
	}

	// Len and Size
	if store.Len() != 5 {
		t.Fatalf("Len should be 5, got %d", store.Len())
	}
	if store.Size() != 5 {
		t.Fatalf("Size should be 5, got %d", store.Size())
	}

	// Remove
	store.Remove(nonce)
	if store.Contains(nonce) {
		t.Fatal("Remove should delete nonce")
	}
	if store.Len() != 4 {
		t.Fatalf("Len should be 4 after Remove, got %d", store.Len())
	}

	// Clear
	store.Clear()
	if store.Len() != 0 {
		t.Fatalf("Clear should empty store, Len = %d", store.Len())
	}

	// Prune with current time
	store = NewReplayStore(ReplayStorePath(filepath.Join(t.TempDir(), "prune.json")))
	oldExpires := time.Now().UTC().Add(-time.Hour)
	if err := store.CheckAndMark(durableTestNonce(t), oldExpires); err == nil {
		t.Fatal("expired should be rejected at CheckAndMark")
	}
	pruned := store.Prune()
	if pruned != 0 {
		t.Fatalf("Prune should return 0 for no expired entries, got %d", pruned)
	}

	// Prune with explicit now that expires entries
	store = NewReplayStore(ReplayStorePath(filepath.Join(t.TempDir(), "prune2.json")))
	nonce = durableTestNonce(t)
	if err := store.CheckAndMark(nonce, time.Now().UTC().Add(time.Hour)); err != nil {
		t.Fatalf("CheckAndMark: %v", err)
	}
	pruned = store.Prune(time.Now().UTC().Add(2 * time.Hour))
	if pruned != 1 {
		t.Fatalf("Prune should remove 1 expired entry, got %d", pruned)
	}
	if store.Len() != 0 {
		t.Fatalf("store should be empty after pruning expired")
	}
}

func TestReplayStoreFailLocked(t *testing.T) {
	// Test failLocked by creating a store that will fail on persist
	base := t.TempDir()
	blocking := filepath.Join(base, "blocked")
	if err := os.WriteFile(blocking, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(blocking, "replay.json")
	store := NewReplayStore(ReplayStorePath(path))
	nonce := durableTestNonce(t)
	// This should fail due to IO error and set s.err
	if err := store.Mark(nonce, time.Now().UTC().Add(time.Hour)); err == nil {
		t.Fatal("Mark should fail when persist fails")
	}
	// After failLocked, Contains should return true (fail-closed)
	if !store.Contains(nonce) {
		t.Fatal("failLocked should make Contains return true")
	}
}
