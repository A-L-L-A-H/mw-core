package approvals

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestRequestAndApproveTier2(t *testing.T) {
	m := NewManager()
	req, err := m.Request("taskos.observatory.start")
	if err != nil {
		t.Fatal(err)
	}
	if req.Status != "pending" {
		t.Fatal("expected pending")
	}
	if err := m.Approve(req.ID, "", false); err != nil {
		t.Fatal(err)
	}
	if req.Status != "approved" {
		t.Fatalf("expected approved, got %q", req.Status)
	}
	if !m.IsNonceConsumed(req.Nonce) {
		t.Fatal("expected tier2 nonce to be consumed")
	}
}

func TestTier3RequiresAdminTypedConfirm(t *testing.T) {
	m := NewManager()
	req, err := m.Request("update.apply", "tier3-nonce-123456")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Approve(req.ID, "CONFIRM", false); err == nil {
		t.Fatal("admin required")
	}
	if m.IsNonceConsumed(req.Nonce) {
		t.Fatal("failed admin approval must not consume nonce")
	}
	if err := m.Approve(req.ID, "no", true); err == nil {
		t.Fatal("typed CONFIRM required")
	}
	if m.IsNonceConsumed(req.Nonce) {
		t.Fatal("failed typed-confirm approval must not consume nonce")
	}
	if err := m.Approve(req.ID, "CONFIRM", true); err != nil {
		t.Fatal(err)
	}
	if req.Status != "approved" {
		t.Fatalf("expected approved, got %q", req.Status)
	}
}

func TestTier3SignedEvidenceAndReplay(t *testing.T) {
	m := NewManager()
	req, err := m.Request("update.apply", "signed-evidence-nonce-123456")
	if err != nil {
		t.Fatal(err)
	}

	evidence, err := m.ApproveWithNonce(req.ID, req.Nonce, "CONFIRM", true)
	if err != nil {
		t.Fatal(err)
	}
	if evidence == nil {
		t.Fatal("missing signed evidence")
	}
	if !evidence.Approved || !evidence.Admin || evidence.TypedConfirm != "CONFIRM" {
		t.Fatalf("unexpected evidence: %#v", evidence)
	}
	if evidence.SignedPlan == nil || evidence.PlanHash != req.PlanHash {
		t.Fatalf("missing signed plan evidence: %#v", evidence)
	}
	if evidence.PlanValid != true || evidence.SignatureValid != true {
		t.Fatalf("signed plan validity fields missing: %#v", evidence)
	}
	if evidence.ExplicitConfirmation != true || evidence.ExplicitConfirm != true || evidence.Confirmed != true {
		t.Fatalf("explicit confirmation fields missing: %#v", evidence)
	}
	if evidence.PlanExpires.Before(time.Now()) || evidence.ExpiresAt.Before(time.Now()) {
		t.Fatal("signed plan expiry must remain in the future")
	}
	if req.ApprovedBy != "operator" || req.ApprovedAt == "" {
		t.Fatalf("missing approver identity evidence: %#v", req)
	}
	if req.Signature == "" || req.PublicKey == "" || req.PlanSignature != req.Signature {
		t.Fatalf("missing signature fields: %#v", req)
	}

	publicBytes, err := base64.RawURLEncoding.DecodeString(req.PublicKey)
	if err != nil {
		t.Fatalf("decode public key: %v", err)
	}
	signatureBytes, err := base64.RawURLEncoding.DecodeString(req.Signature)
	if err != nil {
		t.Fatalf("decode signature: %v", err)
	}
	message, err := json.Marshal(struct {
		PlanHash   string    `json:"plan_hash"`
		Capability string    `json:"capability"`
		Nonce      string    `json:"nonce"`
		Timestamp  time.Time `json:"timestamp"`
	}{req.PlanHash, req.Action, req.Nonce, evidence.At})
	if err != nil {
		t.Fatal(err)
	}
	if !ed25519.Verify(ed25519.PublicKey(publicBytes), message, signatureBytes) {
		t.Fatal("approval evidence signature does not verify")
	}

	if _, err := m.ApproveWithNonce(req.ID, req.Nonce, "CONFIRM", true); err == nil {
		t.Fatal("replayed approval nonce must be rejected")
	}
	if !m.IsNonceConsumed(req.Nonce) || !m.IsReplay(req.Nonce) {
		t.Fatal("approved nonce/request identity was not consumed")
	}
}

func TestNonceMismatchAndIdentityReplay(t *testing.T) {
	m := NewManager()
	const nonce = "replay-bound-nonce-123456"

	req, err := m.Request("update.apply", nonce)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Request("update.apply", nonce); err == nil {
		t.Fatal("same nonce must not be issued twice")
	}
	if err := m.Approve(req.ID, "CONFIRM", true, "wrong-nonce"); err == nil {
		t.Fatal("wrong nonce must be rejected")
	}
	if m.IsNonceConsumed(nonce) {
		t.Fatal("wrong nonce must not consume approval")
	}
	if err := m.Approve(req.ID, "CONFIRM", true, nonce); err != nil {
		t.Fatal(err)
	}
	if !m.IsReplay(req.ID) || !m.IsReplay(nonce) {
		t.Fatal("both nonce and request identity must be replay-bound")
	}
}

func TestConcurrentApproveConsumesOnce(t *testing.T) {
	m := NewManager()
	req, err := m.Request("update.apply", "concurrent-nonce-123456")
	if err != nil {
		t.Fatal(err)
	}

	const workers = 24
	var success atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if err := m.Approve(req.ID, "CONFIRM", true, req.Nonce); err == nil {
				success.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()
	if success.Load() != 1 {
		t.Fatalf("expected exactly one approval success, got %d", success.Load())
	}
	if req.Status != "approved" {
		t.Fatalf("expected approved state, got %q", req.Status)
	}
}

func TestDenyAndKillSwitchStatesAndReplay(t *testing.T) {
	t.Run("deny", func(t *testing.T) {
		m := NewManager()
		req, err := m.Request("taskos.observatory.start", "deny-nonce-123456789")
		if err != nil {
			t.Fatal(err)
		}
		if err := m.Deny(req.ID, req.Nonce); err != nil {
			t.Fatal(err)
		}
		if req.Status != "denied" {
			t.Fatalf("expected denied, got %q", req.Status)
		}
		if err := m.Approve(req.ID, "", false); err == nil {
			t.Fatal("denied request identity must not approve again")
		}
	})

	t.Run("kill-switch-false-preserves-pending", func(t *testing.T) {
		m := NewManager()
		req, err := m.Request("taskos.observatory.start", "kill-false-nonce-123456")
		if err != nil {
			t.Fatal(err)
		}
		m.KillSwitch(false)
		if req.Status != "pending" {
			t.Fatalf("kill-switch false changed pending state: %q", req.Status)
		}
		m.KillSwitch(true)
		if req.Status != "kill-switched" {
			t.Fatalf("expected kill-switched, got %q", req.Status)
		}
		if err := m.Approve(req.ID, "", false); err == nil {
			t.Fatal("kill-switched request identity must not approve")
		}
	})
}

func TestExpiredStateConsumesOnce(t *testing.T) {
	m := NewManager()
	req, err := m.Request("taskos.observatory.start", "expired-nonce-123456789")
	if err != nil {
		t.Fatal(err)
	}
	req.Expires = time.Now().UTC().Add(-time.Minute)
	if err := m.Approve(req.ID, "", false); err == nil {
		t.Fatal("expired approval must fail")
	}
	if req.Status != "expired" {
		t.Fatalf("expected expired, got %q", req.Status)
	}
	if !m.IsNonceConsumed(req.Nonce) || !m.IsReplay(req.ID) {
		t.Fatal("expired approval nonce/request identity must be consumed")
	}
}

func TestConsumeNonceAndRequest(t *testing.T) {
	t.Run("nonce", func(t *testing.T) {
		m := NewManager()
		const nonce = "external-consume-nonce-123"
		req, err := m.Request("update.apply", nonce)
		if err != nil {
			t.Fatal(err)
		}
		if !m.ConsumeNonce(nonce) {
			t.Fatal("nonce should be consumable once")
		}
		if m.ConsumeNonce(nonce) {
			t.Fatal("nonce must not be consumable twice")
		}
		if err := m.Approve(req.ID, "CONFIRM", true, nonce); err == nil {
			t.Fatal("consumed nonce must reject approval")
		}
	})

	t.Run("request", func(t *testing.T) {
		m := NewManager()
		req, err := m.Request("update.apply", "external-request-nonce-123")
		if err != nil {
			t.Fatal(err)
		}
		if !m.ConsumeRequest(req.ID) {
			t.Fatal("request identity should be consumable once")
		}
		if m.ConsumeRequest(req.ID) {
			t.Fatal("request identity must not be consumable twice")
		}
		if err := m.Approve(req.ID, "CONFIRM", true, req.Nonce); err == nil {
			t.Fatal("consumed request identity must reject approval")
		}
	})
}

func TestKillSwitchCancelsPending(t *testing.T) {
	m := NewManager()
	req, err := m.Request("taskos.observatory.start")
	if err != nil {
		t.Fatal(err)
	}
	m.KillSwitch(true)
	list := m.List()
	if len(list) == 0 || list[0].Status != "kill-switched" {
		t.Fatalf("expected kill-switched, got %v", list)
	}
	if !m.IsNonceConsumed(req.Nonce) {
		t.Fatal("kill-switched pending approval nonce should be consumed")
	}
}
