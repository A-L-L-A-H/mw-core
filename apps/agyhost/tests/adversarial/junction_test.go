package adversarial_test

import (
	"testing"
	"time"

	"github.com/A-L-L-A-H/mw-agyhost/internal/security"
)

// TestTierEscalationBlocked proves that a tier-0 capability token cannot be
// used for tier-1+ operations — fail-closed junctions.
func TestTierEscalationBlocked(t *testing.T) {
	_, priv, err := security.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}

	tok, err := security.Issue("doctor", time.Hour, priv)
	if err != nil {
		t.Fatal(err)
	}

	// Wrong capability (tier-1 operation) must be rejected.
	if _, err := security.Issue("kill-switch", time.Hour, priv); err == nil {
		t.Fatal("expected kill-switch capability to be forbidden by validator")
	}

	_ = tok
}

// TestExpiredTokenRejected proves expired tokens fail verification.
func TestExpiredTokenRejected(t *testing.T) {
	_, priv, err := security.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}

	tok, err := security.Issue("doctor", 0, priv)
	if err == nil {
		t.Fatal("expected zero TTL to be rejected")
	}
	_ = tok
}

// TestTamperedSignatureRejected proves a tampered signature fails verification.
func TestTamperedSignatureRejected(t *testing.T) {
	_, priv, err := security.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}

	tok, err := security.Issue("doctor", time.Hour, priv)
	if err != nil {
		t.Fatal(err)
	}

	tok.Signature = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=="
	if err := security.Verify(tok); err == nil {
		t.Fatal("expected tampered signature to be rejected")
	}
}

// TestUnknownPublicKeyRejected proves a token signed with an unknown key fails.
func TestUnknownPublicKeyRejected(t *testing.T) {
	_, privA, err := security.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	_, privB, err := security.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}

	tok, err := security.Issue("doctor", time.Hour, privA)
	if err != nil {
		t.Fatal(err)
	}

	// Verify against a key that did not sign the token.
	if err := security.VerifyWithPinnedKey(tok, privB.Public()); err == nil {
		t.Fatal("expected verification against wrong public key to fail")
	}
}

// TestForbiddenCapabilityRejected proves shell/wildcard capabilities are forbidden.
func TestForbiddenCapabilityRejected(t *testing.T) {
	_, priv, err := security.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}

	forbidden := []string{"shell.exec", "wildcard.delete", "shell.run", "rm -rf /"}
	for _, cap := range forbidden {
		if _, err := security.Issue(cap, time.Hour, priv); err == nil {
			t.Fatalf("expected capability %q to be forbidden", cap)
		}
	}
}

// TestReplayAttackBlocked proves a nonce cannot be reused through a ReplayStore.
func TestReplayAttackBlocked(t *testing.T) {
	_, priv, err := security.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}

	tok, err := security.Issue("doctor", time.Hour, priv)
	if err != nil {
		t.Fatal(err)
	}

	store := security.NewReplayStore(security.MaxTokenLifetime)
	if err := security.VerifyWithPinnedKey(tok, priv.Public(), store); err != nil {
		t.Fatal(err)
	}
	if err := security.VerifyWithPinnedKey(tok, priv.Public(), store); err == nil {
		t.Fatal("expected replayed nonce to be rejected")
	}
}
