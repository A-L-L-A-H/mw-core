// Package security provides capability tokens, replay protection, and an
// elevated capability broker that restricts elevated entrypoint verbs to
// allowlisted capability operations with bounded payloads, nonce replay
// checks, and signed-plan evidence.
package security

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

const (
	// Broker-specific constants
	MaxBrokerPayloadSize = 4 * 1024
	MaxBrokerNonceLength = 64
	MinBrokerNonceLength = 16

	// Broker verification modes
	BrokerModeStrict = "strict"
	BrokerModeAudit  = "audit"
)

// BrokerRequest represents a request to the elevated capability broker.
type BrokerRequest struct {
	Capability string            `json:"capability"`
	Nonce      string            `json:"nonce"`
	Payload    json.RawMessage   `json:"payload,omitempty"`
	Evidence   *ApprovalEvidence `json:"evidence,omitempty"`
	Timestamp  time.Time         `json:"timestamp"`
	Mode       string            `json:"mode,omitempty"`
}

// BrokerResponse represents the broker's response.
type BrokerResponse struct {
	Allowed    bool            `json:"allowed"`
	Result     json.RawMessage `json:"result,omitempty"`
	Error      string          `json:"error,omitempty"`
	Nonce      string          `json:"nonce"`
	VerifiedAt time.Time       `json:"verified_at"`
}

// ApprovalEvidence represents signed approval evidence required for elevation.
type ApprovalEvidence struct {
	PlanHash   string `json:"plan_hash"`
	Signature  string `json:"signature"`
	PublicKey  string `json:"public_key"`
	ApprovedBy string `json:"approved_by"`
	ApprovedAt string `json:"approved_at"`
}

// BrokerConfig configures the elevated capability broker.
type BrokerConfig struct {
	MaxPayloadSize  int
	MaxNonceLength  int
	MinNonceLength  int
	RequireEvidence bool
	AllowedVerbs    []string
	ApprovalKeys    []ed25519.PublicKey
	ReplayStore     *ReplayStore
	Mode            string
}

// Broker is the elevated capability broker.
type Broker struct {
	mu           sync.RWMutex
	config       BrokerConfig
	replayStore  *ReplayStore
	allowedVerbs map[string]struct{}
	approvalKeys []ed25519.PublicKey
}

// NewBroker creates a new elevated capability broker.
func NewBroker(config BrokerConfig) *Broker {
	if config.MaxPayloadSize <= 0 {
		config.MaxPayloadSize = MaxBrokerPayloadSize
	}
	if config.MaxNonceLength <= 0 {
		config.MaxNonceLength = MaxBrokerNonceLength
	}
	if config.MinNonceLength <= 0 {
		config.MinNonceLength = MinBrokerNonceLength
	}
	if config.Mode == "" {
		config.Mode = BrokerModeStrict
	}

	allowedVerbs := make(map[string]struct{})
	for _, verb := range config.AllowedVerbs {
		allowedVerbs[strings.ToLower(strings.TrimSpace(verb))] = struct{}{}
	}
	if len(allowedVerbs) == 0 {
		// Default allowed verbs for elevated operations
		allowedVerbs["update.apply"] = struct{}{}
		allowedVerbs["elevated.broker"] = struct{}{}
		allowedVerbs["quarantine.restore"] = struct{}{}
	}

	replayStore := config.ReplayStore
	if replayStore == nil {
		replayStore = NewReplayStore()
	}

	b := &Broker{
		config:       config,
		replayStore:  replayStore,
		allowedVerbs: allowedVerbs,
		approvalKeys: config.ApprovalKeys,
	}

	// If no approval keys provided, use embedded pins
	if len(b.approvalKeys) == 0 {
		b.approvalKeys = ApprovedPublicKeyList()
	}

	return b
}

// VerifyRequest validates a broker request and returns a response.
func (b *Broker) VerifyRequest(req *BrokerRequest) *BrokerResponse {
	now := time.Now().UTC()
	resp := &BrokerResponse{
		Nonce:      req.Nonce,
		VerifiedAt: now,
	}

	// Validate nonce
	if !b.validBrokerNonce(req.Nonce) {
		resp.Error = "invalid nonce length or encoding"
		return resp
	}

	// Check replay
	if err := b.replayStore.CheckAndMark(req.Nonce, now.Add(MaxTokenLifetime)); err != nil {
		resp.Error = "replayed nonce"
		return resp
	}

	// Validate capability
	if err := validateCapability(req.Capability); err != nil {
		resp.Error = fmt.Sprintf("capability validation failed: %v", err)
		return resp
	}

	// Check if capability is an allowed verb for elevation
	lowerCap := strings.ToLower(strings.TrimSpace(req.Capability))
	if _, ok := b.allowedVerbs[lowerCap]; !ok {
		resp.Error = fmt.Sprintf("capability not allowed for elevation: %s", lowerCap)
		return resp
	}

	// Validate payload size
	if len(req.Payload) > b.config.MaxPayloadSize {
		resp.Error = fmt.Sprintf("payload exceeds maximum size of %d bytes", b.config.MaxPayloadSize)
		return resp
	}

	// Validate timestamp (must be recent)
	if req.Timestamp.IsZero() {
		resp.Error = "missing timestamp"
		return resp
	}
	if req.Timestamp.After(now) || now.Sub(req.Timestamp) > MaxTokenLifetime {
		resp.Error = "timestamp out of acceptable range"
		return resp
	}

	// Require evidence in strict mode
	if b.config.Mode == BrokerModeStrict || b.config.RequireEvidence {
		if req.Evidence == nil {
			resp.Error = "signed approval evidence required"
			return resp
		}
		if err := b.verifyEvidence(req.Evidence, req); err != nil {
			resp.Error = fmt.Sprintf("evidence verification failed: %v", err)
			return resp
		}
	}

	// All checks passed
	resp.Allowed = true
	resp.Result = json.RawMessage(`{"status":"approved"}`)
	return resp
}

// validBrokerNonce validates a broker nonce.
func (b *Broker) validBrokerNonce(nonce string) bool {
	if nonce == "" || len(nonce) > b.config.MaxNonceLength {
		return false
	}
	if len(nonce) < b.config.MinNonceLength {
		return false
	}
	// Allow base64url encoded nonces (as generated by Issue)
	if decoded, err := base64.RawURLEncoding.DecodeString(nonce); err == nil {
		return len(decoded) >= MinNonceLength && len(decoded) <= MaxNonceLength
	}
	// Allow bounded plain text nonces for compatibility
	for _, r := range nonce {
		if r < 0x21 || r > 0x7e {
			return false
		}
	}
	return true
}

// verifyEvidence verifies the approval evidence signature.
func (b *Broker) verifyEvidence(evidence *ApprovalEvidence, req *BrokerRequest) error {
	if evidence == nil {
		return errors.New("nil evidence")
	}
	if evidence.PlanHash == "" {
		return errors.New("missing plan hash")
	}
	if evidence.Signature == "" {
		return errors.New("missing signature")
	}
	if evidence.PublicKey == "" {
		return errors.New("missing public key")
	}
	if evidence.ApprovedBy == "" {
		return errors.New("missing approver")
	}
	if evidence.ApprovedAt == "" {
		return errors.New("missing approval timestamp")
	}

	// Decode public key
	pubKey, err := decodePublicKey(evidence.PublicKey)
	if err != nil {
		return fmt.Errorf("invalid public key: %w", err)
	}

	// Verify public key is pinned
	matched := false
	for _, pinned := range b.approvalKeys {
		if bytes.Equal(pubKey, pinned) {
			matched = true
			break
		}
	}
	if !matched {
		return errors.New("public key not pinned")
	}

	// Decode signature
	sig, err := base64.RawURLEncoding.DecodeString(evidence.Signature)
	if err != nil {
		sig, err = base64.URLEncoding.DecodeString(evidence.Signature)
	}
	if err != nil || len(sig) != ed25519.SignatureSize {
		return errors.New("invalid signature encoding")
	}

	// Create the message that was signed (plan hash + request details)
	msg := b.evidenceMessage(evidence.PlanHash, req)
	if !ed25519.Verify(pubKey, msg, sig) {
		return errors.New("invalid signature")
	}

	// Verify approval timestamp is recent
	approvedAt, err := time.Parse(time.RFC3339Nano, evidence.ApprovedAt)
	if err != nil {
		return errors.New("invalid approval timestamp format")
	}
	now := time.Now().UTC()
	if approvedAt.After(now) || now.Sub(approvedAt) > MaxTokenLifetime {
		return errors.New("approval timestamp out of range")
	}

	return nil
}

// evidenceMessage creates the message that was signed for evidence.
func (b *Broker) evidenceMessage(planHash string, req *BrokerRequest) []byte {
	data := struct {
		PlanHash   string    `json:"plan_hash"`
		Capability string    `json:"capability"`
		Nonce      string    `json:"nonce"`
		Timestamp  time.Time `json:"timestamp"`
	}{
		PlanHash:   planHash,
		Capability: req.Capability,
		Nonce:      req.Nonce,
		Timestamp:  req.Timestamp,
	}
	msg, _ := json.Marshal(data)
	return msg
}

// IssueApprovalEvidence creates signed approval evidence for a plan.
func IssueApprovalEvidence(planHash string, req *BrokerRequest, priv ed25519.PrivateKey) (*ApprovalEvidence, error) {
	if planHash == "" {
		return nil, errors.New("empty plan hash")
	}
	if req == nil {
		return nil, errors.New("nil request")
	}
	if len(priv) != ed25519.PrivateKeySize {
		return nil, errors.New("invalid Ed25519 private key")
	}

	pub, ok := priv.Public().(ed25519.PublicKey)
	if !ok || len(pub) != ed25519.PublicKeySize {
		return nil, errors.New("invalid Ed25519 public key")
	}

	msg := struct {
		PlanHash   string    `json:"plan_hash"`
		Capability string    `json:"capability"`
		Nonce      string    `json:"nonce"`
		Timestamp  time.Time `json:"timestamp"`
	}{
		PlanHash:   planHash,
		Capability: req.Capability,
		Nonce:      req.Nonce,
		Timestamp:  req.Timestamp,
	}
	msgBytes, err := json.Marshal(msg)
	if err != nil {
		return nil, err
	}

	sig := ed25519.Sign(priv, msgBytes)

	return &ApprovalEvidence{
		PlanHash:   planHash,
		Signature:  base64.RawURLEncoding.EncodeToString(sig),
		PublicKey:  base64.RawURLEncoding.EncodeToString(pub),
		ApprovedBy: "operator",
		ApprovedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}, nil
}

// RejectResponse returns a standard rejection response.
func (b *Broker) RejectResponse(nonce, reason string) *BrokerResponse {
	return &BrokerResponse{
		Allowed:    false,
		Error:      reason,
		Nonce:      nonce,
		VerifiedAt: time.Now().UTC(),
	}
}

// GetConfig returns a copy of the broker config.
func (b *Broker) GetConfig() BrokerConfig {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.config
}

// SetConfig updates the broker config (thread-safe).
func (b *Broker) SetConfig(config BrokerConfig) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.config = config
	// Rebuild allowed verbs
	b.allowedVerbs = make(map[string]struct{})
	for _, verb := range config.AllowedVerbs {
		b.allowedVerbs[strings.ToLower(strings.TrimSpace(verb))] = struct{}{}
	}
	if len(b.allowedVerbs) == 0 {
		b.allowedVerbs["update.apply"] = struct{}{}
		b.allowedVerbs["elevated.broker"] = struct{}{}
		b.allowedVerbs["quarantine.restore"] = struct{}{}
	}
	if config.ReplayStore != nil {
		b.replayStore = config.ReplayStore
	}
	if len(config.ApprovalKeys) > 0 {
		b.approvalKeys = config.ApprovalKeys
	} else {
		b.approvalKeys = ApprovedPublicKeyList()
	}
}
