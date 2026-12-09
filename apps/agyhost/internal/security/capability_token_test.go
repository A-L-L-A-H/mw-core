package security

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestPrintGeneratedPin(t *testing.T) {
	pub, _, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	for i, b := range pub {
		if i%8 == 0 {
			if i != 0 {
				t.Log(" ")
			}
		}
		_ = b
	}
	t.Logf("%x", []byte(pub))
	t.Log(base64.RawURLEncoding.EncodeToString(pub))
}

func TestCapabilityTokenRoundTrip(t *testing.T) {
	pub, priv, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	tok, err := Issue("discovery.list", 5*time.Minute, priv)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyWithPinnedKey(tok, pub); err != nil {
		t.Fatal(err)
	}
	s, err := EncodeToken(tok)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeToken(s)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyWithPinnedKey(decoded, pub); err != nil {
		t.Fatal(err)
	}
}

func TestCapabilityTokenTamper(t *testing.T) {
	pub, priv, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	tok, err := Issue("doctor", 5*time.Minute, priv)
	if err != nil {
		t.Fatal(err)
	}
	copied := *tok
	tok = &copied
	tok.Capability = "shell.exec"
	if err := VerifyWithPinnedKey(tok, pub); err == nil {
		t.Fatal("tampered token should fail")
	}
}

func TestCapabilityTokenRejectsMalformedFields(t *testing.T) {
	pub, priv, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	valid, err := Issue("doctor", 5*time.Minute, priv)
	if err != nil {
		t.Fatal(err)
	}

	for _, raw := range [][]byte{
		nil,
		[]byte(`{}`),
		[]byte(`{"pub":"!","sig":"!","exp":"bad"}`),
		[]byte(`{"pub":"a","sig":"b","exp":"9999-12-31T23:59:59Z"}`),
	} {
		var tok CapabilityToken
		if len(raw) == 0 {
			continue
		}
		if json.Unmarshal(raw, &tok) == nil {
			if err := VerifyWithPinnedKey(&tok, pub); err == nil {
				t.Fatalf("malformed token unexpectedly verified: %q", raw)
			}
		}
	}

	for _, capability := range []string{"host.status", "shell.exec", "wildcard.delete", "free-form shell"} {
		if _, err := Issue(capability, 5*time.Minute, priv); err == nil {
			t.Fatalf("forbidden or unallowlisted capability accepted: %q", capability)
		}
	}

	future := *valid
	future.IssuedAt = time.Now().UTC().Add(time.Hour)
	future.Signature = ""
	futureUnsigned, err := unsignedTokenBytes(&future)
	if err != nil {
		t.Fatal(err)
	}
	future.Signature = base64.RawURLEncoding.EncodeToString(signBytes(priv, futureUnsigned))
	if err := VerifyWithPinnedKey(&future, pub); err == nil {
		t.Fatal("future-issued token unexpectedly verified")
	}

	expired := *valid
	expired.IssuedAt = time.Now().UTC().Add(-2 * time.Hour)
	expired.ExpiresAt = time.Now().UTC().Add(-time.Hour)
	expiredUnsigned, err := unsignedTokenBytes(&expired)
	if err != nil {
		t.Fatal(err)
	}
	expired.Signature = base64.RawURLEncoding.EncodeToString(signBytes(priv, expiredUnsigned))
	if err := VerifyWithPinnedKey(&expired, pub); err == nil {
		t.Fatal("expired token unexpectedly verified")
	}
}

func signBytes(priv ed25519.PrivateKey, msg []byte) []byte {
	return ed25519.Sign(priv, msg)
}

func FuzzCapabilityTokenVerify(f *testing.F) {
	pub, priv, err := GenerateKeyPair()
	if err != nil {
		f.Fatal(err)
	}
	valid, err := Issue("doctor", 24*time.Hour, priv)
	if err != nil {
		f.Fatal(err)
	}
	validJSON, err := json.Marshal(valid)
	if err != nil {
		f.Fatal(err)
	}

	f.Add(validJSON)
	f.Add([]byte(`{}`))
	f.Add([]byte(`null`))
	f.Add([]byte(`{"pub":"!","sig":"!","exp":"bad"}`))
	f.Add([]byte(`[]`))

	f.Fuzz(func(t *testing.T, raw []byte) {
		var tok CapabilityToken
		if err := json.Unmarshal(raw, &tok); err == nil {
			_ = VerifyWithPinnedKey(&tok, pub)
		}
	})
}

func TestCapabilityTokenZeroCoverageFunctions(t *testing.T) {
	pub, priv, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}

	// Verify (0% coverage) uses the EMBEDDED pins, so a freshly generated
	// keypair is (correctly) rejected as "not pinned". Assert that rejection
	// path, then exercise the accepted path by temporarily pinning the
	// generated public key via the package-level pin set.
	tok, err := Issue("doctor", time.Hour, priv)
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(tok); err == nil {
		t.Fatal("Verify should reject a token whose key is not embedded-pinned")
	} else if !strings.Contains(err.Error(), "not pinned") {
		t.Fatalf("Verify should fail with a not-pinned error, got %v", err)
	}
	origPinned := PinnedEd25519PublicKey
	origApproved := ApprovedEd25519PublicKeys
	PinnedEd25519PublicKey = pub
	ApprovedEd25519PublicKeys = []ed25519.PublicKey{pub}
	t.Cleanup(func() {
		PinnedEd25519PublicKey = origPinned
		ApprovedEd25519PublicKeys = origApproved
	})
	if err := Verify(tok); err != nil {
		t.Fatalf("Verify failed for embedded-pinned token: %v", err)
	}

	// VerifyWithPinnedKeyAndReplay (0%)
	store := NewReplayStore()
	if err := VerifyWithPinnedKeyAndReplay(tok, pub, store); err != nil {
		t.Fatalf("VerifyWithPinnedKeyAndReplay failed: %v", err)
	}
	// Replay should fail
	if err := VerifyWithPinnedKeyAndReplay(tok, pub, store); err == nil {
		t.Fatal("replay should be rejected")
	}

	// VerifyWithPinnedKeyAndReplayStore (0%)
	store2 := NewReplayStore()
	if err := VerifyWithPinnedKeyAndReplayStore(tok, pub, store2); err != nil {
		t.Fatalf("VerifyWithPinnedKeyAndReplayStore failed: %v", err)
	}
	if err := VerifyWithPinnedKeyAndReplayStore(tok, pub, store2); err == nil {
		t.Fatal("replay should be rejected")
	}

	// VerifyWithReplayStore (0%)
	store3 := NewReplayStore()
	if err := VerifyWithReplayStore(tok, store3); err != nil {
		t.Fatalf("VerifyWithReplayStore failed: %v", err)
	}
	if err := VerifyWithReplayStore(tok, store3); err == nil {
		t.Fatal("replay should be rejected")
	}

	// VerifyWithReplay (0%) - with no args
	store4 := NewReplayStore()
	if err := VerifyWithReplay(tok, store4); err != nil {
		t.Fatalf("VerifyWithReplay failed: %v", err)
	}
	if err := VerifyWithReplay(tok, store4); err == nil {
		t.Fatal("replay should be rejected")
	}

	// GetPinnedPublicKeys (0%) / GetApprovedPublicKeys (0%)
	// Both getters return ApprovedPublicKeyList(), so comparing lengths
	// asserts nothing. Assert the pinned key content instead.
	pins := GetPinnedPublicKeys()
	if len(pins) == 0 {
		t.Fatal("GetPinnedPublicKeys should return non-empty")
	}
	approved := GetApprovedPublicKeys()
	if len(approved) == 0 {
		t.Fatal("GetApprovedPublicKeys should return non-empty")
	}
	if !bytes.Equal(pins[0], pub) {
		t.Fatal("GetPinnedPublicKeys should contain the pinned public key")
	}
	if !bytes.Equal(approved[0], pub) {
		t.Fatal("GetApprovedPublicKeys should contain the pinned public key")
	}

	// normalizePinnedKey (23.1%) - test with different key formats
	normalized, err := normalizePinnedKey(pub)
	if err != nil {
		t.Fatalf("normalizePinnedKey with PublicKey failed: %v", err)
	}
	if len(normalized) != ed25519.PublicKeySize {
		t.Fatalf("normalized key wrong size: %d", len(normalized))
	}
	normalized, err = normalizePinnedKey([]byte(pub))
	if err != nil {
		t.Fatalf("normalizePinnedKey with []byte failed: %v", err)
	}
	if len(normalized) != ed25519.PublicKeySize {
		t.Fatalf("normalized key wrong size: %d", len(normalized))
	}
	encoded := base64.RawURLEncoding.EncodeToString(pub)
	normalized, err = normalizePinnedKey(encoded)
	if err != nil {
		t.Fatalf("normalizePinnedKey with base64 string failed: %v", err)
	}
	if len(normalized) != ed25519.PublicKeySize {
		t.Fatalf("normalized key wrong size: %d", len(normalized))
	}
	hexEncoded := hex.EncodeToString(pub) // 64 chars = 32 bytes hex
	normalized, err = normalizePinnedKey(hexEncoded)
	if err != nil {
		t.Fatalf("normalizePinnedKey with hex string failed: %v", err)
	}
	if len(normalized) != ed25519.PublicKeySize {
		t.Fatalf("normalized key wrong size: %d", len(normalized))
	}
	normalized, err = normalizePinnedKey(&pub)
	if err != nil {
		t.Fatalf("normalizePinnedKey with *PublicKey failed: %v", err)
	}
	if len(normalized) != ed25519.PublicKeySize {
		t.Fatalf("normalized key wrong size: %d", len(normalized))
	}

	// verifyBasic (56.2%) - test via VerifyWithPinnedKey with bad key
	badPub, _, _ := GenerateKeyPair()
	if err := VerifyWithPinnedKey(tok, badPub); err == nil {
		t.Fatal("VerifyWithPinnedKey should reject token with wrong pinned key")
	}
}
