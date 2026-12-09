package security

import (
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"
)

// FuzzCapabilityBroker exercises only pure Broker.VerifyRequest validation.
// It deliberately creates no processes, shells, network clients, or external mutations.
func FuzzCapabilityBroker(f *testing.F) {
	validNonce := base64.RawURLEncoding.EncodeToString([]byte("valid-nonce-16-bytes-long"))
	pinnedKey := base64.RawURLEncoding.EncodeToString(PinnedEd25519PublicKey)

	// Replay: the same nonce is verified twice.
	f.Add("update.apply", validNonce, []byte(`{"version":"1"}`), "test-plan", "", pinnedKey)
	// Shell capability is rejected regardless of otherwise valid-looking input.
	f.Add("shell.exec", validNonce, []byte(`{"command":"echo unsafe"}`), "shell-plan", "", pinnedKey)
	// Unknown verbs are rejected by allowlist validation.
	f.Add("unknown.capability", validNonce, []byte(`{}`), "unknown-plan", "", pinnedKey)
	// Malformed plan/evidence fields reach evidence decoding checks.
	f.Add("update.apply", validNonce, []byte(`{"plan":`), "%%%", "%%%", "not-a-pinned-key")
	// Oversized payload crosses the configured broker limit.
	f.Add("update.apply", validNonce, make([]byte, MaxBrokerPayloadSize+1), "large-plan", "", pinnedKey)

	f.Fuzz(func(t *testing.T, capability, nonce string, payload []byte, planHash, signature, publicKey string) {
		timestamp := time.Now().UTC()
		broker := NewBroker(BrokerConfig{
			Mode:        BrokerModeStrict,
			ReplayStore: NewReplayStore(),
		})

		req := &BrokerRequest{
			Capability: capability,
			Nonce:      nonce,
			Timestamp:  timestamp,
			Payload:    json.RawMessage(payload),
			Evidence: &ApprovalEvidence{
				PlanHash:   planHash,
				Signature:  signature,
				PublicKey:  publicKey,
				ApprovedBy: "fuzz",
				ApprovedAt: timestamp.Format(time.RFC3339Nano),
			},
		}

		// First validation can mark a replayable nonce.
		_ = broker.VerifyRequest(req)
		// Exercise replay detection for repeated requests, as well as the normal
		// one-shot validation path. Both calls are in-memory and have no side effects.
		_ = broker.VerifyRequest(req)
	})
}
