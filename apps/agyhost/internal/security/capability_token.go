package security

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

const (
	NonceMinLength = 16
	NonceMaxLength = 64
	MinNonceLength = NonceMinLength
	MaxNonceLength = NonceMaxLength
	NonceMinBytes  = NonceMinLength
	NonceMaxBytes  = NonceMaxLength

	MaxTokenLifetime      = 24 * time.Hour
	MaxCapabilityLifetime = MaxTokenLifetime
	MaxLifetime           = MaxTokenLifetime

	maxEncodedTokenSize = 16 * 1024
)

// PinnedEd25519PublicKey is an embedded trust pin.  It contains public key
// material only.  Callers may additionally pin a deployment-specific key with
// VerifyWithPinnedKey.
var PinnedEd25519PublicKey = ed25519.PublicKey{
	0x8E, 0x5E, 0x82, 0x03, 0x29, 0xE7, 0xB0, 0xAE,
	0x8E, 0x5E, 0x82, 0x03, 0x29, 0xE7, 0xB0, 0xAE,
	0x8E, 0x5E, 0x82, 0x03, 0x29, 0xE7, 0xB0, 0xAE,
	0x8E, 0x5E, 0x82, 0x03, 0x29, 0xE7, 0xB0, 0xAE,
}

// Compatibility aliases for the package-level embedded approved-key set.
var PinnedPublicKey = ed25519.PublicKey(append([]byte(nil), PinnedEd25519PublicKey...))
var EmbeddedPinnedPublicKey = ed25519.PublicKey(append([]byte(nil), PinnedEd25519PublicKey...))
var ApprovedEd25519PublicKeys = []ed25519.PublicKey{append(ed25519.PublicKey(nil), PinnedEd25519PublicKey...)}
var PinnedEd25519PublicKeys = []ed25519.PublicKey{append(ed25519.PublicKey(nil), PinnedEd25519PublicKey...)}
var ApprovedPublicKeys = []ed25519.PublicKey{append(ed25519.PublicKey(nil), PinnedEd25519PublicKey...)}
var PinnedPublicKeys = []ed25519.PublicKey{append(ed25519.PublicKey(nil), PinnedEd25519PublicKey...)}
var TrustedEd25519PublicKeys = []ed25519.PublicKey{append(ed25519.PublicKey(nil), PinnedEd25519PublicKey...)}

var allowedCapabilities = map[string]struct{}{
	"doctor":                   {},
	"discovery.list":           {},
	"taskos.snapshot":          {},
	"report.generate":          {},
	"taskos.observatory.start": {},
	"quarantine.restore":       {},
	"elevated.broker":          {},
	"update.apply":             {},
}

type CapabilityToken struct {
	Capability string    `json:"cap"`
	IssuedAt   time.Time `json:"iat"`
	ExpiresAt  time.Time `json:"exp"`
	Nonce      string    `json:"nonce"`
	PublicKey  string    `json:"pub"`
	Signature  string    `json:"sig"`
}

func Issue(capability string, ttl time.Duration, priv ed25519.PrivateKey) (*CapabilityToken, error) {
	if err := validateCapability(capability); err != nil {
		return nil, err
	}
	if ttl <= 0 {
		return nil, errors.New("token lifetime must be positive")
	}
	if ttl > MaxTokenLifetime {
		return nil, fmt.Errorf("token lifetime exceeds maximum of %s", MaxTokenLifetime)
	}
	if len(priv) != ed25519.PrivateKeySize {
		return nil, errors.New("invalid Ed25519 private key")
	}
	pub, ok := priv.Public().(ed25519.PublicKey)
	if !ok || len(pub) != ed25519.PublicKeySize {
		return nil, errors.New("invalid Ed25519 public key")
	}

	nonceBytes := make([]byte, 32)
	if _, err := rand.Read(nonceBytes); err != nil {
		return nil, err
	}
	issuedAt := time.Now().UTC()
	tok := &CapabilityToken{
		Capability: capability,
		IssuedAt:   issuedAt,
		ExpiresAt:  issuedAt.Add(ttl),
		Nonce:      base64.RawURLEncoding.EncodeToString(nonceBytes),
		PublicKey:  base64.RawURLEncoding.EncodeToString(pub),
	}
	unsigned, err := unsignedTokenBytes(tok)
	if err != nil {
		return nil, err
	}
	tok.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(priv, unsigned))
	return tok, nil
}

func unsignedTokenBytes(tok *CapabilityToken) ([]byte, error) {
	copyOfToken := *tok
	copyOfToken.Signature = ""
	b, err := json.Marshal(&copyOfToken)
	if err != nil {
		return nil, err
	}
	if len(b) > maxEncodedTokenSize {
		return nil, errors.New("token is too large")
	}
	return b, nil
}

func validateCapability(capability string) error {
	trimmed := strings.TrimSpace(capability)
	if trimmed == "" {
		return errors.New("empty capability")
	}
	if trimmed != capability {
		return errors.New("invalid capability")
	}
	lower := strings.ToLower(trimmed)
	if lower == "shell.exec" || lower == "wildcard.delete" {
		return fmt.Errorf("capability is forbidden: %s", lower)
	}
	if strings.Contains(lower, "shell") || strings.Contains(lower, "wildcard") {
		return fmt.Errorf("capability is forbidden: %s", lower)
	}
	if strings.ContainsAny(lower, " \t\r\n\x00") {
		return errors.New("free-form shell capability is forbidden")
	}
	if _, ok := allowedCapabilities[lower]; !ok {
		return fmt.Errorf("capability not allowlisted: %s", lower)
	}
	return nil
}

func validNonce(nonce string) bool {
	if nonce == "" || len(nonce) > 1024 {
		return false
	}
	for _, r := range nonce {
		if r < 0x21 || r > 0x7e {
			return false
		}
	}
	// Canonical Issue() nonces are raw-base64url and 16-64 bytes after decode.
	if decoded, err := base64.RawURLEncoding.DecodeString(nonce); err == nil {
		if len(decoded) >= NonceMinLength && len(decoded) <= NonceMaxLength {
			return true
		}
	}
	// Preserve compatibility for plain, bounded caller-generated textual nonces.
	return len(nonce) >= NonceMinLength && len(nonce) <= NonceMaxLength
}

func decodePublicKey(value string) (ed25519.PublicKey, error) {
	if value == "" {
		return nil, errors.New("missing public key")
	}
	b, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		b, err = base64.URLEncoding.DecodeString(value)
	}
	if err != nil {
		return nil, errors.New("invalid public key encoding")
	}
	if len(b) != ed25519.PublicKeySize {
		return nil, errors.New("invalid public key length")
	}
	return ed25519.PublicKey(b), nil
}

func normalizePinnedKey(pinned any) (ed25519.PublicKey, error) {
	switch key := pinned.(type) {
	case ed25519.PublicKey:
		if len(key) == ed25519.PublicKeySize {
			return ed25519.PublicKey(append([]byte(nil), key...)), nil
		}
	case []byte:
		if len(key) == ed25519.PublicKeySize {
			return ed25519.PublicKey(append([]byte(nil), key...)), nil
		}
	case string:
		if b, err := decodePublicKey(key); err == nil {
			return b, nil
		}
		if len(key) == ed25519.PublicKeySize*2 {
			if b, err := hex.DecodeString(key); err == nil && len(b) == ed25519.PublicKeySize {
				return ed25519.PublicKey(b), nil
			}
		}
	case *ed25519.PublicKey:
		if key != nil && len(*key) == ed25519.PublicKeySize {
			return ed25519.PublicKey(append([]byte(nil), (*key)...)), nil
		}
	}
	return nil, errors.New("invalid pinned Ed25519 public key")
}

func embeddedPins() []ed25519.PublicKey {
	pins := make([]ed25519.PublicKey, 0, 16)
	add := func(key ed25519.PublicKey) {
		if len(key) != ed25519.PublicKeySize {
			return
		}
		copyKey := append(ed25519.PublicKey(nil), key...)
		for _, existing := range pins {
			if bytes.Equal(existing, copyKey) {
				return
			}
		}
		pins = append(pins, copyKey)
	}
	add(PinnedEd25519PublicKey)
	add(PinnedPublicKey)
	add(EmbeddedPinnedPublicKey)
	for _, set := range [][]ed25519.PublicKey{ApprovedEd25519PublicKeys, PinnedEd25519PublicKeys, ApprovedPublicKeys, PinnedPublicKeys, TrustedEd25519PublicKeys} {
		for _, key := range set {
			add(key)
		}
	}
	return pins
}

func verifyBasic(tok *CapabilityToken, pinnedKey any) error {
	if tok == nil {
		return errors.New("nil token")
	}
	if err := validateCapability(tok.Capability); err != nil {
		return err
	}
	if !validNonce(tok.Nonce) {
		return errors.New("invalid nonce length or encoding")
	}

	now := time.Now().UTC()
	if tok.IssuedAt.IsZero() {
		return errors.New("missing issued-at timestamp")
	}
	if tok.IssuedAt.After(now) {
		return errors.New("token issued-at is in the future")
	}
	if tok.ExpiresAt.IsZero() {
		return errors.New("missing expiry timestamp")
	}
	if !tok.ExpiresAt.After(tok.IssuedAt) {
		return errors.New("token expiry must be after issued-at")
	}
	if tok.ExpiresAt.Sub(tok.IssuedAt) > MaxTokenLifetime {
		return errors.New("token lifetime exceeds maximum")
	}
	if !tok.ExpiresAt.After(now) {
		return errors.New("token expired")
	}

	tokenPub, err := decodePublicKey(tok.PublicKey)
	if err != nil {
		return err
	}
	var trustedKey ed25519.PublicKey
	if pinnedKey != nil {
		trustedKey, err = normalizePinnedKey(pinnedKey)
		if err != nil {
			return err
		}
		if !bytes.Equal(tokenPub, trustedKey) {
			return errors.New("token public key is not pinned")
		}
	} else {
		matched := false
		for _, candidate := range embeddedPins() {
			if bytes.Equal(tokenPub, candidate) {
				trustedKey = candidate
				matched = true
				break
			}
		}
		if !matched {
			return errors.New("token public key is not pinned")
		}
	}

	sig, err := base64.RawURLEncoding.DecodeString(tok.Signature)
	if err != nil {
		sig, err = base64.URLEncoding.DecodeString(tok.Signature)
	}
	if err != nil || len(sig) != ed25519.SignatureSize {
		return errors.New("invalid signature encoding")
	}
	unsigned, err := unsignedTokenBytes(tok)
	if err != nil {
		return err
	}
	if !ed25519.Verify(trustedKey, unsigned, sig) {
		return errors.New("invalid signature")
	}
	return nil
}

func parseReplayStoreOption(options ...*ReplayStore) *ReplayStore {
	for _, store := range options {
		if store != nil {
			return store
		}
	}
	return nil
}

// Verify uses the embedded approved Ed25519 public-key pins.
func Verify(tok *CapabilityToken, replayStores ...*ReplayStore) error {
	if err := verifyBasic(tok, nil); err != nil {
		return err
	}
	if store := parseReplayStoreOption(replayStores...); store != nil {
		if err := store.CheckAndMark(tok.Nonce, tok.ExpiresAt); err != nil {
			return err
		}
	}
	return nil
}

// VerifyWithPinnedKey verifies the token public key and signature against the
// caller-pinned Ed25519 key.
func VerifyWithPinnedKey(tok *CapabilityToken, pinnedPubKey any, replayStores ...*ReplayStore) error {
	if err := verifyBasic(tok, pinnedPubKey); err != nil {
		return err
	}
	if store := parseReplayStoreOption(replayStores...); store != nil {
		if err := store.CheckAndMark(tok.Nonce, tok.ExpiresAt); err != nil {
			return err
		}
	}
	return nil
}

func VerifyWithPinnedKeyAndReplay(tok *CapabilityToken, pinnedPubKey any, store *ReplayStore) error {
	return VerifyWithPinnedKey(tok, pinnedPubKey, store)
}

func VerifyWithPinnedKeyAndReplayStore(tok *CapabilityToken, pinnedPubKey any, store *ReplayStore) error {
	return VerifyWithPinnedKey(tok, pinnedPubKey, store)
}

func VerifyWithReplayStore(tok *CapabilityToken, store *ReplayStore) error {
	return Verify(tok, store)
}

func VerifyWithReplay(tok *CapabilityToken, args ...any) error {
	var store *ReplayStore
	var pinned any
	for _, arg := range args {
		switch value := arg.(type) {
		case *ReplayStore:
			store = value
		case ReplayStore:
			store = &value
		case nil:
		default:
			pinned = value
		}
	}
	if pinned != nil {
		return VerifyWithPinnedKey(tok, pinned, store)
	}
	return Verify(tok, store)
}

func GenerateKeyPair() (ed25519.PublicKey, ed25519.PrivateKey, error) {
	return ed25519.GenerateKey(rand.Reader)
}

func ApprovedPublicKeyList() []ed25519.PublicKey {
	pins := embeddedPins()
	result := make([]ed25519.PublicKey, len(pins))
	for i, pin := range pins {
		result[i] = append(ed25519.PublicKey(nil), pin...)
	}
	return result
}

func GetPinnedPublicKeys() []ed25519.PublicKey   { return ApprovedPublicKeyList() }
func GetApprovedPublicKeys() []ed25519.PublicKey { return ApprovedPublicKeyList() }

func EncodeToken(tok *CapabilityToken) (string, error) {
	if tok == nil {
		return "", errors.New("nil token")
	}
	b, err := json.Marshal(tok)
	if err != nil {
		return "", err
	}
	if len(b) > maxEncodedTokenSize {
		return "", errors.New("token is too large")
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func DecodeToken(s string) (*CapabilityToken, error) {
	if s == "" {
		return nil, errors.New("empty token encoding")
	}
	if len(s) > maxEncodedTokenSize {
		return nil, errors.New("token encoding is too large")
	}
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		b, err = base64.URLEncoding.DecodeString(s)
	}
	if err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	if len(b) > maxEncodedTokenSize {
		return nil, errors.New("token is too large")
	}

	decoder := json.NewDecoder(bytes.NewReader(b))
	var tok CapabilityToken
	if err := decoder.Decode(&tok); err != nil {
		return nil, err
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err == nil {
		return nil, errors.New("trailing JSON data")
	} else if !errors.Is(err, io.EOF) {
		return nil, err
	}
	return &tok, nil
}
