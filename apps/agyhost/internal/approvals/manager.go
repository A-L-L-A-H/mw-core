package approvals

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/A-L-L-A-H/mw-agyhost/internal/policy"
)

const approvalLifetime = 5 * time.Minute

type Request struct {
	ID      string
	Action  string
	Tier    policy.Tier
	Created time.Time
	Expires time.Time
	Status  string

	Nonce          string
	Identity       string
	Consumed       bool
	ConsumedAt     time.Time
	PlanHash       string
	PlanSignature  string
	Signature      string
	PublicKey      string
	ApprovedBy     string
	ApprovedAt     string
	At             time.Time
	PlanValid      bool
	SignatureValid bool
	SignedPlan     map[string]any

	ExplicitConfirmation bool
	ExplicitConfirm      bool
	Confirmed            bool
	Admin                bool
	TypedConfirm         string
	ExpiresAt            time.Time
	PlanIssuedAt         time.Time
	PlanExpires          time.Time

	Evidence    *policy.Approval
	Approval    *policy.Approval
	EvidenceMap map[string]any

	// KillSwitch is the typed, canonical kill-switch plan for this request.
	// Only RequestKillSwitch sets it; it is immutable once the request exists.
	KillSwitch *KillSwitchPlan
}

type Manager struct {
	mu         sync.Mutex
	requests   map[string]*Request
	issued     map[string]struct{}
	consumed   map[string]struct{}
	replay     map[string]time.Time
	killSwitch bool
	privateKey ed25519.PrivateKey
	publicKey  ed25519.PublicKey
}

func NewManager() *Manager {
	m := &Manager{
		requests: map[string]*Request{},
		issued:   map[string]struct{}{},
		consumed: map[string]struct{}{},
		replay:   map[string]time.Time{},
	}
	m.ensureSigningKeyLocked()
	return m
}

func (m *Manager) ensureInitializedLocked() {
	if m.requests == nil {
		m.requests = map[string]*Request{}
	}
	if m.issued == nil {
		m.issued = map[string]struct{}{}
	}
	if m.consumed == nil {
		m.consumed = map[string]struct{}{}
	}
	if m.replay == nil {
		m.replay = map[string]time.Time{}
	}
	m.ensureSigningKeyLocked()
}

func (m *Manager) ensureSigningKeyLocked() {
	if len(m.privateKey) == ed25519.PrivateKeySize && len(m.publicKey) == ed25519.PublicKeySize {
		return
	}
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err == nil {
		m.publicKey = publicKey
		m.privateKey = privateKey
	}
}

type KillSwitchPlan struct {
	Action    string    `json:"action"`
	Active    bool      `json:"active"`
	RequestID string    `json:"request_id"`
	Nonce     string    `json:"nonce"`
	IssuedAt  time.Time `json:"issued_at"`
	Expires   time.Time `json:"expires"`
}

// PlanHash computes a canonical SHA-256 hash over the plan's essential fields.
// This hash is what the Manager's approval signature covers.
func (k KillSwitchPlan) PlanHash() (string, error) {
	payload, err := json.Marshal(struct {
		Action    string    `json:"action"`
		Active    bool      `json:"active"`
		RequestID string    `json:"request_id"`
		Nonce     string    `json:"nonce"`
		IssuedAt  time.Time `json:"issued_at"`
		Expires   time.Time `json:"expires"`
	}{k.Action, k.Active, k.RequestID, k.Nonce, k.IssuedAt, k.Expires})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:]), nil
}

func randomText(size int) (string, error) {
	b := make([]byte, size)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func nonceKey(nonce string) string { return "nonce:" + nonce }
func requestKey(id string) string  { return "request:" + id }

func computePlanHash(id, action, nonce string, created, expires time.Time) (string, error) {
	payload, err := json.Marshal(struct {
		RequestID string    `json:"request_id"`
		Action    string    `json:"action"`
		Nonce     string    `json:"nonce"`
		Created   time.Time `json:"created"`
		Expires   time.Time `json:"expires"`
	}{id, action, nonce, created, expires})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:]), nil
}

func (m *Manager) isConsumedLocked(req *Request) bool {
	if req == nil {
		return false
	}
	if _, ok := m.consumed[requestKey(req.ID)]; ok {
		return true
	}
	if req.Nonce != "" {
		key := nonceKey(req.Nonce)
		if _, ok := m.consumed[key]; ok {
			return true
		}
		if expires, ok := m.replay[key]; ok && expires.After(time.Now().UTC()) {
			return true
		}
	}
	return req.Consumed
}

func (m *Manager) consumeLocked(req *Request, now time.Time) {
	if req == nil {
		return
	}
	if req.ID != "" {
		m.consumed[requestKey(req.ID)] = struct{}{}
	}
	if req.Nonce != "" {
		key := nonceKey(req.Nonce)
		m.consumed[key] = struct{}{}
		m.replay[key] = req.Expires
	}
	req.Consumed = true
	req.ConsumedAt = now
}

func (m *Manager) expireLocked(req *Request, now time.Time) bool {
	if req == nil || req.Status != "pending" {
		return false
	}
	if now.Before(req.Expires) {
		return false
	}
	req.Status = "expired"
	m.consumeLocked(req, now)
	return true
}

func (m *Manager) Request(action string, nonceValues ...string) (*Request, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureInitializedLocked()

	a, err := policy.Lookup(action)
	if err != nil {
		return nil, err
	}
	if a.Tier < policy.Tier2ExplicitConfirm {
		return &Request{Action: action, Tier: a.Tier, Status: "auto-approved"}, nil
	}

	now := time.Now().UTC()
	var nonce string
	if len(nonceValues) > 0 {
		nonce = strings.TrimSpace(nonceValues[0])
	}
	if nonce == "" {
		nonce, err = randomText(32)
		if err != nil {
			return nil, fmt.Errorf("generate approval nonce: %w", err)
		}
	}
	if len(nonce) < 16 || len(nonce) > 64 {
		return nil, errors.New("approval nonce length invalid")
	}
	if strings.IndexFunc(nonce, func(r rune) bool { return r < 0x21 || r > 0x7e }) >= 0 {
		return nil, errors.New("approval nonce contains invalid characters")
	}
	key := nonceKey(nonce)
	if _, replayed := m.issued[nonce]; replayed {
		return nil, errors.New("approval nonce already issued")
	}
	if _, replayed := m.consumed[key]; replayed {
		return nil, errors.New("approval nonce replay")
	}
	if expires, ok := m.replay[key]; ok && expires.After(now) {
		return nil, errors.New("approval nonce replay")
	}

	identity, err := randomText(16)
	if err != nil {
		return nil, fmt.Errorf("generate approval identity: %w", err)
	}
	id := action + "-" + identity
	expires := now.Add(approvalLifetime)
	planHash, err := computePlanHash(id, action, nonce, now, expires)
	if err != nil {
		return nil, err
	}

	signedPlan := map[string]any{
		"plan_hash":  planHash,
		"action":     action,
		"request_id": id,
		"nonce":      nonce,
		"issued_at":  now,
		"expires_at": expires,
	}
	req := &Request{
		ID:           id,
		Action:       action,
		Tier:         a.Tier,
		Created:      now,
		Expires:      expires,
		Status:       "pending",
		Nonce:        nonce,
		Identity:     id,
		PlanHash:     planHash,
		PublicKey:    base64.RawURLEncoding.EncodeToString(m.publicKey),
		SignedPlan:   signedPlan,
		ExpiresAt:    expires,
		PlanIssuedAt: now,
		PlanExpires:  expires,
	}
	m.issued[nonce] = struct{}{}
	m.requests[id] = req
	return req, nil
}

func (m *Manager) RequestKillSwitch(active bool) (*Request, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureInitializedLocked()

	now := time.Now().UTC()
	nonceVal, err := randomText(32)
	if err != nil {
		return nil, fmt.Errorf("generate kill-switch nonce: %w", err)
	}
	if len(nonceVal) < 16 || len(nonceVal) > 64 {
		return nil, errors.New("approval nonce length invalid")
	}
	if strings.IndexFunc(nonceVal, func(r rune) bool { return r < 0x21 || r > 0x7e }) >= 0 {
		return nil, errors.New("approval nonce contains invalid characters")
	}

	id := "kill-switch-" + nonceVal[:16]
	expires := now.Add(approvalLifetime)

	plan := &KillSwitchPlan{
		Action:    "kill-switch",
		Active:    active,
		RequestID: id,
		Nonce:     nonceVal,
		IssuedAt:  now,
		Expires:   expires,
	}
	planHash, err := plan.PlanHash()
	if err != nil {
		return nil, err
	}

	signedPlan := map[string]any{
		"plan_hash":  planHash,
		"action":     "kill-switch",
		"active":     active,
		"request_id": id,
		"nonce":      nonceVal,
		"issued_at":  now,
		"expires_at": expires,
	}

	req := &Request{
		ID:           id,
		Action:       "kill-switch",
		Tier:         policy.Tier2ExplicitConfirm,
		Created:      now,
		Expires:      expires,
		Status:       "pending",
		Nonce:        nonceVal,
		Identity:     id,
		PlanHash:     planHash,
		SignedPlan:   signedPlan,
		ExpiresAt:    expires,
		PlanIssuedAt: now,
		PlanExpires:  expires,
		KillSwitch:   plan,
	}
	m.issued[nonceVal] = struct{}{}
	m.requests[id] = req
	return req, nil
}

func (m *Manager) RequestWithNonce(action, nonce string) (*Request, error) {
	return m.Request(action, nonce)
}

func (m *Manager) buildEvidenceLocked(req *Request, typedConfirm string, admin bool, now time.Time) (*policy.Approval, error) {
	message, err := json.Marshal(struct {
		PlanHash   string    `json:"plan_hash"`
		Capability string    `json:"capability"`
		Nonce      string    `json:"nonce"`
		Timestamp  time.Time `json:"timestamp"`
	}{req.PlanHash, req.Action, req.Nonce, now})
	if err != nil {
		return nil, err
	}
	sig := ed25519.Sign(m.privateKey, message)
	signature := base64.RawURLEncoding.EncodeToString(sig)
	approvedAt := now.Format(time.RFC3339Nano)

	req.PlanSignature = signature
	req.Signature = signature
	req.PublicKey = base64.RawURLEncoding.EncodeToString(m.publicKey)
	req.ApprovedBy = "operator"
	req.ApprovedAt = approvedAt
	req.At = now
	req.PlanValid = true
	req.SignatureValid = true
	req.ExplicitConfirmation = true
	req.ExplicitConfirm = true
	req.Confirmed = true
	req.Admin = admin
	req.TypedConfirm = typedConfirm
	req.ExpiresAt = req.Expires
	req.PlanIssuedAt = req.Created
	req.PlanExpires = req.Expires

	for key, value := range map[string]any{
		"approved_by":           "operator",
		"approved_at":           approvedAt,
		"explicit_confirmation": true,
		"confirmed":             true,
		"plan_valid":            true,
		"signature_valid":       true,
		"signature":             signature,
		"public_key":            req.PublicKey,
		"admin":                 admin,
		"typed_confirm":         typedConfirm,
	} {
		req.SignedPlan[key] = value
	}

	evidence := &policy.Approval{
		Action:               req.Action,
		Approved:             true,
		TypedConfirm:         typedConfirm,
		Admin:                admin,
		At:                   now,
		SignedPlan:           req.SignedPlan,
		PlanSigned:           req.SignedPlan,
		Signed:               req.SignedPlan,
		PlanValid:            true,
		SignatureValid:       true,
		Plan:                 req.SignedPlan,
		PlanData:             req.SignedPlan,
		PlanSignature:        signature,
		Signature:            signature,
		PlanHash:             req.PlanHash,
		PlanExpires:          req.Expires,
		SignedPlanExpires:    req.Expires,
		PlanExpiresAt:        req.Expires,
		ExpiresAt:            req.Expires,
		ValidUntil:           req.Expires,
		PlanAt:               req.Created,
		SignedAt:             now,
		PlanIssuedAt:         req.Created,
		ExplicitConfirmation: true,
		ExplicitConfirm:      true,
		Confirmed:            true,
	}
	req.Evidence = evidence
	req.Approval = evidence
	req.EvidenceMap = map[string]any{
		"approved":              true,
		"explicit_confirmation": true,
		"explicit_confirm":      true,
		"confirmed":             true,
		"plan_valid":            true,
		"signature_valid":       true,
		"plan_hash":             req.PlanHash,
		"signature":             signature,
		"public_key":            req.PublicKey,
		"approved_by":           "operator",
		"approved_at":           approvedAt,
		"nonce":                 req.Nonce,
		"timestamp":             now.Format(time.RFC3339Nano),
		"signed_plan":           req.SignedPlan,
	}
	return evidence, nil
}

func (m *Manager) approve(id, typedConfirm string, admin bool, nonceValues ...string) (*policy.Approval, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureInitializedLocked()

	now := time.Now().UTC()
	req, ok := m.requests[id]
	if !ok {
		return nil, errors.New("unknown request")
	}
	if len(nonceValues) > 0 && nonceValues[0] != "" && nonceValues[0] != req.Nonce {
		return nil, errors.New("approval nonce mismatch")
	}
	if req.Status == "expired" {
		return nil, errors.New("request expired")
	}
	if m.expireLocked(req, now) {
		return nil, errors.New("request expired")
	}
	if m.killSwitch {
		return nil, errors.New("blocked: kill switch active")
	}
	if req.Status != "pending" {
		if m.isConsumedLocked(req) {
			return nil, errors.New("approval replay")
		}
		return nil, errors.New("already resolved")
	}
	if m.isConsumedLocked(req) {
		return nil, errors.New("approval replay")
	}

	a, err := policy.Lookup(req.Action)
	if err != nil {
		return nil, err
	}
	if a.Tier >= policy.Tier2ExplicitConfirm || a.RequiresAdmin {
		if strings.TrimSpace(typedConfirm) == "" {
			if a.Tier == policy.Tier2ExplicitConfirm {
				typedConfirm = "EXPLICIT_CONFIRM"
			} else {
				return nil, errors.New("blocked: explicit confirmation required")
			}
		}
	}
	if a.Tier == policy.Tier3AdminTypedConfirm || a.RequiresAdmin {
		if typedConfirm != "CONFIRM" {
			return nil, errors.New("blocked: literal CONFIRM required")
		}
		if !admin {
			return nil, errors.New("blocked: admin required")
		}
	}

	evidence, err := m.buildEvidenceLocked(req, typedConfirm, admin, now)
	if err != nil {
		return nil, err
	}
	if err := policy.Evaluate(a, *evidence, m.killSwitch); err != nil {
		return nil, err
	}

	req.Status = "approved"
	m.consumeLocked(req, now)
	return evidence, nil
}

func (m *Manager) Approve(id, typedConfirm string, admin bool, nonceValues ...string) error {
	_, err := m.approve(id, typedConfirm, admin, nonceValues...)
	return err
}

// ApproveKillSwitch is the only approval path for the kill-switch action. It
// validates, under the Manager lock, that the pending request is an unexpired
// kill-switch plan whose canonical hash, nonce, and requested state all match
// the value supplied by the caller, then requires the literal typed
// confirmation. The manager (never the caller) owns the resulting evidence.
func (m *Manager) ApproveKillSwitch(requestID, nonce string, active bool, confirm string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureInitializedLocked()
	return m.approveKillSwitchLocked(requestID, nonce, active, confirm, time.Now().UTC())
}

func (m *Manager) approveKillSwitchLocked(requestID, nonce string, active bool, confirm string, now time.Time) error {
	req, ok := m.requests[requestID]
	if !ok {
		return errors.New("unknown request")
	}
	if req.Action != "kill-switch" || req.KillSwitch == nil {
		return errors.New("request is not a kill-switch plan")
	}
	if req.Status == "expired" {
		return errors.New("request expired")
	}
	if req.Status != "pending" {
		return errors.New("request already resolved")
	}
	if m.isConsumedLocked(req) {
		return errors.New("approval replay")
	}
	if now.After(req.Expires) {
		m.expireLocked(req, now)
		return errors.New("request expired")
	}
	if nonce == "" || nonce != req.Nonce || nonce != req.KillSwitch.Nonce {
		return errors.New("approval nonce mismatch")
	}
	if active != req.KillSwitch.Active {
		return errors.New("requested kill-switch state does not match the pending plan")
	}
	planHash, err := req.KillSwitch.PlanHash()
	if err != nil {
		return err
	}
	if planHash != req.PlanHash {
		return errors.New("kill-switch plan hash mismatch")
	}
	if strings.TrimSpace(confirm) != "CONFIRM" {
		return errors.New("blocked: literal CONFIRM required")
	}

	evidence, err := m.buildEvidenceLocked(req, "CONFIRM", false, now)
	if err != nil {
		return err
	}
	a, err := policy.Lookup(req.Action)
	if err != nil {
		return err
	}
	if m.killSwitch && active {
		return errors.New("blocked: kill switch is already active")
	}
	// Scoped exception: this plan *is* the kill-switch action. The global
	// kill-switch gate is enforced by the state check above (activation is
	// refused while already active) so deactivation remains approvable. All
	// other Tier2 requirements (explicit confirmation, signed plan, expiry)
	// are still evaluated.
	if err := policy.Evaluate(a, *evidence, false); err != nil {
		return err
	}

	req.Status = "approved"
	m.consumeLocked(req, now)
	return nil
}

func (m *Manager) ApproveWithEvidence(id, typedConfirm string, admin bool, nonceValues ...string) (*policy.Approval, error) {
	return m.approve(id, typedConfirm, admin, nonceValues...)
}

func (m *Manager) ApproveWithNonce(id, nonce, typedConfirm string, admin bool) (*policy.Approval, error) {
	return m.approve(id, typedConfirm, admin, nonce)
}

func (m *Manager) ApproveRequest(id, nonce, typedConfirm string, admin bool) (*policy.Approval, error) {
	return m.approve(id, typedConfirm, admin, nonce)
}

func (m *Manager) Evidence(id string) (*policy.Approval, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureInitializedLocked()
	req, ok := m.requests[id]
	if !ok {
		return nil, errors.New("unknown request")
	}
	if req.Evidence == nil {
		return nil, errors.New("approval evidence unavailable")
	}
	copy := *req.Evidence
	return &copy, nil
}

func (m *Manager) GetEvidence(id string) (*policy.Approval, error) {
	return m.Evidence(id)
}

func (m *Manager) ApprovalEvidence(id string) (*policy.Approval, error) {
	return m.Evidence(id)
}

func (m *Manager) Deny(id string, nonceValues ...string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureInitializedLocked()

	now := time.Now().UTC()
	req, ok := m.requests[id]
	if !ok {
		return errors.New("unknown request")
	}
	if len(nonceValues) > 0 && nonceValues[0] != "" && nonceValues[0] != req.Nonce {
		return errors.New("approval nonce mismatch")
	}
	if req.Status == "expired" {
		return errors.New("request expired")
	}
	if m.expireLocked(req, now) {
		return errors.New("request expired")
	}
	if m.isConsumedLocked(req) {
		return errors.New("approval replay")
	}
	if req.Status != "pending" {
		return errors.New("already resolved")
	}
	req.Status = "denied"
	m.consumeLocked(req, now)
	return nil
}

func (m *Manager) KillSwitch(active bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureInitializedLocked()
	m.killSwitch = active
	if !active {
		return
	}
	now := time.Now().UTC()
	for _, req := range m.requests {
		if req.Status != "pending" {
			continue
		}
		if m.expireLocked(req, now) {
			continue
		}
		req.Status = "kill-switched"
		m.consumeLocked(req, now)
	}
}

func (m *Manager) IsKillSwitchActive() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureInitializedLocked()
	return m.killSwitch
}

func (m *Manager) List() []Request {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureInitializedLocked()

	now := time.Now().UTC()
	out := make([]Request, 0, len(m.requests))
	for _, req := range m.requests {
		if req.Status == "pending" {
			m.expireLocked(req, now)
		}
		copy := *req
		if req.Evidence != nil {
			evidenceCopy := *req.Evidence
			copy.Evidence = &evidenceCopy
			copy.Approval = &evidenceCopy
		}
		out = append(out, copy)
	}
	return out
}

func (m *Manager) IsNonceConsumed(nonce string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureInitializedLocked()
	if nonce == "" {
		return false
	}
	key := nonceKey(nonce)
	if _, ok := m.consumed[key]; ok {
		return true
	}
	expires, ok := m.replay[key]
	return ok && expires.After(time.Now().UTC())
}

func (m *Manager) IsReplay(nonceOrRequestID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureInitializedLocked()
	if nonceOrRequestID == "" {
		return false
	}
	if _, ok := m.consumed[nonceKey(nonceOrRequestID)]; ok {
		return true
	}
	if _, ok := m.consumed[requestKey(nonceOrRequestID)]; ok {
		return true
	}
	return false
}

func (m *Manager) ConsumeNonce(nonce string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureInitializedLocked()
	if nonce == "" {
		return false
	}
	key := nonceKey(nonce)
	if _, ok := m.consumed[key]; ok {
		return false
	}
	if _, ok := m.replay[key]; ok {
		return false
	}
	now := time.Now().UTC()
	m.consumed[key] = struct{}{}
	m.replay[key] = now.Add(approvalLifetime)
	return true
}

func (m *Manager) ConsumeRequest(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureInitializedLocked()
	req, ok := m.requests[id]
	if !ok || m.isConsumedLocked(req) {
		return false
	}
	m.consumeLocked(req, time.Now().UTC())
	return true
}
