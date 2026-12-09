package security

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"
)

func TestBrokerRejectsShellPayload(t *testing.T) {
	broker := NewBroker(BrokerConfig{
		Mode: BrokerModeStrict,
	})

	req := &BrokerRequest{
		Capability: "shell.exec",
		Nonce:      base64.RawURLEncoding.EncodeToString([]byte("valid-nonce-16-bytes-long")),
		Timestamp:  time.Now().UTC(),
	}

	resp := broker.VerifyRequest(req)
	if resp.Allowed {
		t.Fatal("broker should reject shell.exec capability")
	}
	if resp.Error == "" {
		t.Fatal("expected error for shell capability")
	}
}

func TestBrokerRejectsReplayedNonce(t *testing.T) {
	replayStore := NewReplayStore()
	broker := NewBroker(BrokerConfig{
		Mode:        BrokerModeStrict,
		ReplayStore: replayStore,
	})

	nonce := base64.RawURLEncoding.EncodeToString([]byte("valid-nonce-16-bytes-long"))
	req := &BrokerRequest{
		Capability: "update.apply",
		Nonce:      nonce,
		Timestamp:  time.Now().UTC(),
		Evidence: &ApprovalEvidence{
			PlanHash:   "test-plan-hash",
			Signature:  "dummy-sig",
			PublicKey:  base64.RawURLEncoding.EncodeToString(PinnedEd25519PublicKey),
			ApprovedBy: "operator",
			ApprovedAt: time.Now().UTC().Format(time.RFC3339Nano),
		},
	}

	// First request - just call it, we don't need the result
	_ = broker.VerifyRequest(req)
	// Second request with same nonce should fail
	resp2 := broker.VerifyRequest(req)
	if resp2.Allowed {
		t.Fatal("broker should reject replayed nonce")
	}
	if resp2.Error == "" || !contains(resp2.Error, "replay") {
		t.Fatalf("expected replay error, got: %s", resp2.Error)
	}
}

func TestBrokerRequiresSignedApprovalEvidence(t *testing.T) {
	broker := NewBroker(BrokerConfig{
		Mode:            BrokerModeStrict,
		RequireEvidence: true,
	})

	req := &BrokerRequest{
		Capability: "update.apply",
		Nonce:      base64.RawURLEncoding.EncodeToString([]byte("valid-nonce-16-bytes-long")),
		Timestamp:  time.Now().UTC(),
		// No evidence provided
	}

	resp := broker.VerifyRequest(req)
	if resp.Allowed {
		t.Fatal("broker should require signed approval evidence")
	}
	if resp.Error == "" || !contains(resp.Error, "evidence") {
		t.Fatalf("expected evidence error, got: %s", resp.Error)
	}
}

func TestBrokerAcceptsValidRequestWithEvidence(t *testing.T) {
	pub, priv, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}

	replayStore := NewReplayStore()
	broker := NewBroker(BrokerConfig{
		Mode:         BrokerModeStrict,
		ReplayStore:  replayStore,
		ApprovalKeys: []ed25519.PublicKey{pub},
	})

	req := &BrokerRequest{
		Capability: "update.apply",
		Nonce:      base64.RawURLEncoding.EncodeToString([]byte("valid-nonce-16-bytes-long")),
		Timestamp:  time.Now().UTC(),
		Payload:    json.RawMessage(`{"version":"1.0.0"}`),
	}

	evidence, err := IssueApprovalEvidence("test-plan-hash-123", req, priv)
	if err != nil {
		t.Fatal(err)
	}
	req.Evidence = evidence

	resp := broker.VerifyRequest(req)
	if !resp.Allowed {
		t.Fatalf("broker should accept valid request with evidence: %s", resp.Error)
	}
}

func TestBrokerRejectsInvalidNonce(t *testing.T) {
	broker := NewBroker(BrokerConfig{
		Mode: BrokerModeStrict,
	})

	tests := []struct {
		name  string
		nonce string
	}{
		{"empty", ""},
		{"too-short", "abc"},
		{"too-long", string(make([]byte, MaxBrokerNonceLength+1))},
		{"invalid-chars", "nonce\nwith\nnewlines"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := &BrokerRequest{
				Capability: "update.apply",
				Nonce:      tc.nonce,
				Timestamp:  time.Now().UTC(),
				Evidence: &ApprovalEvidence{
					PlanHash:   "test",
					Signature:  "sig",
					PublicKey:  base64.RawURLEncoding.EncodeToString(PinnedEd25519PublicKey),
					ApprovedBy: "operator",
					ApprovedAt: time.Now().UTC().Format(time.RFC3339Nano),
				},
			}
			resp := broker.VerifyRequest(req)
			if resp.Allowed {
				t.Fatalf("broker should reject invalid nonce: %s", tc.name)
			}
		})
	}
}

func TestBrokerRejectsOversizedPayload(t *testing.T) {
	broker := NewBroker(BrokerConfig{
		Mode:           BrokerModeStrict,
		MaxPayloadSize: 100,
	})

	oversizedPayload := make([]byte, 200)
	req := &BrokerRequest{
		Capability: "update.apply",
		Nonce:      base64.RawURLEncoding.EncodeToString([]byte("valid-nonce-16-bytes-long")),
		Timestamp:  time.Now().UTC(),
		Payload:    json.RawMessage(oversizedPayload),
		Evidence: &ApprovalEvidence{
			PlanHash:   "test",
			Signature:  "sig",
			PublicKey:  base64.RawURLEncoding.EncodeToString(PinnedEd25519PublicKey),
			ApprovedBy: "operator",
			ApprovedAt: time.Now().UTC().Format(time.RFC3339Nano),
		},
	}

	resp := broker.VerifyRequest(req)
	if resp.Allowed {
		t.Fatal("broker should reject oversized payload")
	}
	if !contains(resp.Error, "payload") {
		t.Fatalf("expected payload size error, got: %s", resp.Error)
	}
}

func TestBrokerRejectsFutureTimestamp(t *testing.T) {
	broker := NewBroker(BrokerConfig{
		Mode: BrokerModeStrict,
	})

	req := &BrokerRequest{
		Capability: "update.apply",
		Nonce:      base64.RawURLEncoding.EncodeToString([]byte("valid-nonce-16-bytes-long")),
		Timestamp:  time.Now().UTC().Add(time.Hour), // Future timestamp
		Evidence: &ApprovalEvidence{
			PlanHash:   "test",
			Signature:  "sig",
			PublicKey:  base64.RawURLEncoding.EncodeToString(PinnedEd25519PublicKey),
			ApprovedBy: "operator",
			ApprovedAt: time.Now().UTC().Format(time.RFC3339Nano),
		},
	}

	resp := broker.VerifyRequest(req)
	if resp.Allowed {
		t.Fatal("broker should reject future timestamp")
	}
	if !contains(resp.Error, "timestamp") {
		t.Fatalf("expected timestamp error, got: %s", resp.Error)
	}
}

func TestBrokerRejectsOldTimestamp(t *testing.T) {
	broker := NewBroker(BrokerConfig{
		Mode: BrokerModeStrict,
	})

	req := &BrokerRequest{
		Capability: "update.apply",
		Nonce:      base64.RawURLEncoding.EncodeToString([]byte("valid-nonce-16-bytes-long")),
		Timestamp:  time.Now().UTC().Add(-2 * MaxTokenLifetime), // Too old
		Evidence: &ApprovalEvidence{
			PlanHash:   "test",
			Signature:  "sig",
			PublicKey:  base64.RawURLEncoding.EncodeToString(PinnedEd25519PublicKey),
			ApprovedBy: "operator",
			ApprovedAt: time.Now().UTC().Format(time.RFC3339Nano),
		},
	}

	resp := broker.VerifyRequest(req)
	if resp.Allowed {
		t.Fatal("broker should reject old timestamp")
	}
	if !contains(resp.Error, "timestamp") {
		t.Fatalf("expected timestamp error, got: %s", resp.Error)
	}
}

func TestBrokerAuditModeAllowsWithoutEvidence(t *testing.T) {
	broker := NewBroker(BrokerConfig{
		Mode:            BrokerModeAudit,
		RequireEvidence: false,
	})

	req := &BrokerRequest{
		Capability: "update.apply",
		Nonce:      base64.RawURLEncoding.EncodeToString([]byte("valid-nonce-16-bytes-long")),
		Timestamp:  time.Now().UTC(),
		// No evidence in audit mode
	}

	resp := broker.VerifyRequest(req)
	if !resp.Allowed {
		t.Fatalf("broker in audit mode should allow without evidence: %s", resp.Error)
	}
}

func TestBrokerRejectsUnknownCapability(t *testing.T) {
	broker := NewBroker(BrokerConfig{
		Mode: BrokerModeStrict,
	})

	req := &BrokerRequest{
		Capability: "unknown.capability",
		Nonce:      base64.RawURLEncoding.EncodeToString([]byte("valid-nonce-16-bytes-long")),
		Timestamp:  time.Now().UTC(),
		Evidence: &ApprovalEvidence{
			PlanHash:   "test",
			Signature:  "sig",
			PublicKey:  base64.RawURLEncoding.EncodeToString(PinnedEd25519PublicKey),
			ApprovedBy: "operator",
			ApprovedAt: time.Now().UTC().Format(time.RFC3339Nano),
		},
	}

	resp := broker.VerifyRequest(req)
	if resp.Allowed {
		t.Fatal("broker should reject unknown capability")
	}
	if !contains(resp.Error, "not allowed") && !contains(resp.Error, "allowlisted") {
		t.Fatalf("expected capability error, got: %s", resp.Error)
	}
}

func TestBrokerRejectsUnpinnedEvidenceKey(t *testing.T) {
	_, priv, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}

	replayStore := NewReplayStore()
	broker := NewBroker(BrokerConfig{
		Mode:        BrokerModeStrict,
		ReplayStore: replayStore,
		// No custom approval keys - will use embedded pins
	})

	req := &BrokerRequest{
		Capability: "update.apply",
		Nonce:      base64.RawURLEncoding.EncodeToString([]byte("valid-nonce-16-bytes-long")),
		Timestamp:  time.Now().UTC(),
	}

	evidence, err := IssueApprovalEvidence("test-plan-hash", req, priv)
	if err != nil {
		t.Fatal(err)
	}
	req.Evidence = evidence

	resp := broker.VerifyRequest(req)
	if resp.Allowed {
		t.Fatal("broker should reject evidence with unpinned key")
	}
	if !contains(resp.Error, "pinned") {
		t.Fatalf("expected pinned key error, got: %s", resp.Error)
	}
}

func TestIssueApprovalEvidence(t *testing.T) {
	_, priv, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}

	req := &BrokerRequest{
		Capability: "update.apply",
		Nonce:      base64.RawURLEncoding.EncodeToString([]byte("valid-nonce-16-bytes-long")),
		Timestamp:  time.Now().UTC(),
	}

	evidence, err := IssueApprovalEvidence("test-plan-hash", req, priv)
	if err != nil {
		t.Fatal(err)
	}
	if evidence.PlanHash != "test-plan-hash" {
		t.Fatalf("plan hash mismatch: %s", evidence.PlanHash)
	}
	if evidence.Signature == "" {
		t.Fatal("empty signature")
	}
	if evidence.PublicKey == "" {
		t.Fatal("empty public key")
	}
	if evidence.ApprovedBy == "" {
		t.Fatal("empty approver")
	}
	if evidence.ApprovedAt == "" {
		t.Fatal("empty approval time")
	}
}

func TestIssueApprovalEvidenceErrors(t *testing.T) {
	_, priv, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}

	req := &BrokerRequest{
		Capability: "update.apply",
		Nonce:      base64.RawURLEncoding.EncodeToString([]byte("valid-nonce-16-bytes-long")),
		Timestamp:  time.Now().UTC(),
	}

	tests := []struct {
		name       string
		planHash   string
		request    *BrokerRequest
		privateKey ed25519.PrivateKey
		wantError  bool
	}{
		{"empty-plan-hash", "", req, priv, true},
		{"nil-request", "hash", nil, priv, true},
		{"invalid-private-key", "hash", req, ed25519.PrivateKey{}, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := IssueApprovalEvidence(tc.planHash, tc.request, tc.privateKey)
			if tc.wantError && err == nil {
				t.Fatal("expected error")
			}
			if !tc.wantError && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && (s[:len(substr)] == substr || contains(s[1:], substr)))
}

func TestBrokerZeroCoverageMethods(t *testing.T) {
	pub, priv, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}

	replayStore := NewReplayStore()
	broker := NewBroker(BrokerConfig{
		Mode:         BrokerModeStrict,
		ReplayStore:  replayStore,
		ApprovalKeys: []ed25519.PublicKey{pub},
	})

	req := &BrokerRequest{
		Capability: "update.apply",
		Nonce:      base64.RawURLEncoding.EncodeToString([]byte("valid-nonce-16-bytes-long")),
		Timestamp:  time.Now().UTC(),
	}

	// Build signed evidence
	evidence, err := IssueApprovalEvidence("test-plan-hash", req, priv)
	if err != nil {
		t.Fatal(err)
	}
	req.Evidence = evidence

	// First request should succeed
	resp := broker.VerifyRequest(req)
	if !resp.Allowed {
		t.Fatalf("broker should accept valid request: %s", resp.Error)
	}

	// RejectResponse (0% coverage)
	rejectResp := broker.RejectResponse("test-nonce", "policy violation")
	if rejectResp.Allowed {
		t.Fatal("RejectResponse should not be allowed")
	}
	if rejectResp.Error != "policy violation" {
		t.Fatalf("RejectResponse error mismatch: %q", rejectResp.Error)
	}
	if rejectResp.Nonce != "test-nonce" {
		t.Fatalf("RejectResponse nonce mismatch: %q", rejectResp.Nonce)
	}

	// GetConfig / SetConfig (0% coverage)
	cfg := broker.GetConfig()
	if cfg.Mode != BrokerModeStrict {
		t.Fatalf("GetConfig mode mismatch: %q", cfg.Mode)
	}
	newConfig := BrokerConfig{
		Mode:            BrokerModeAudit,
		RequireEvidence: false,
	}
	broker.SetConfig(newConfig)
	// GetConfig / SetConfig (0% coverage). GetConfig returns the stored
	// config as-is; SetConfig replaces it wholesale (it only re-resolves
	// default verbs / pinned keys inside the Broker internals, not in the
	// config value returned by GetConfig).
	cfg2 := broker.GetConfig()
	if cfg2.Mode != BrokerModeAudit {
		t.Fatalf("SetConfig/GetConfig mode mismatch: expected audit, got %q", cfg2.Mode)
	}
	if cfg2.RequireEvidence {
		t.Fatal("GetConfig RequireEvidence should be false")
	}
	if len(cfg2.ApprovalKeys) != 0 {
		t.Fatalf("GetConfig should reflect empty ApprovalKeys (SetConfig replaced config), got %d", len(cfg2.ApprovalKeys))
	}
	if len(cfg2.AllowedVerbs) != 0 {
		t.Fatalf("GetConfig should reflect empty AllowedVerbs (SetConfig replaced config), got %d", len(cfg2.AllowedVerbs))
	}
	if cfg2.MaxPayloadSize != 0 {
		t.Fatalf("GetConfig MaxPayloadSize should be 0 (unset in newConfig), got %d", cfg2.MaxPayloadSize)
	}
}

func FuzzBrokerVerify(f *testing.F) {
	pub, priv, err := GenerateKeyPair()
	if err != nil {
		f.Fatal(err)
	}

	replayStore := NewReplayStore()
	broker := NewBroker(BrokerConfig{
		Mode:         BrokerModeStrict,
		ReplayStore:  replayStore,
		ApprovalKeys: []ed25519.PublicKey{pub},
	})

	// Add seed corpus
	validReq := &BrokerRequest{
		Capability: "update.apply",
		Nonce:      base64.RawURLEncoding.EncodeToString([]byte("valid-nonce-16-bytes-long")),
		Timestamp:  time.Now().UTC(),
	}
	// Sign with priv so the seed corpus contains a genuinely ACCEPTED
	// request (evidence public key == pinned pub), which is the most
	// valuable fuzz seed; a nil private key would silently degrade this
	// seed to the "missing evidence" rejection path.
	evidence, _ := IssueApprovalEvidence("test-hash", validReq, priv)
	validReq.Evidence = evidence
	validJSON, _ := json.Marshal(validReq)
	f.Add(validJSON)
	f.Add([]byte(`{}`))
	f.Add([]byte(`{"capability":"shell.exec"}`))
	f.Add([]byte(`{"nonce":""}`))
	f.Add([]byte(`{"capability":"update.apply","nonce":"short"}`))

	f.Fuzz(func(t *testing.T, raw []byte) {
		var req BrokerRequest
		if err := json.Unmarshal(raw, &req); err != nil {
			return
		}
		_ = broker.VerifyRequest(&req)
	})
}
