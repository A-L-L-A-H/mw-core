// Package mwauth verifies RS256 OIDC JWT access tokens issued by mw-doodlebook.
package mwauth

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Claims represents validated identity claims from DoodleBook OIDC.
type Claims struct {
	Subject  string `json:"sub"`
	TenantID string `json:"tid"`
	Role     string `json:"role"`
	Email    string `json:"email"`
	Scope    string `json:"scope"`
	Issuer   string `json:"iss"`
	Expires  int64  `json:"exp"`
}

// Verifier caches JWKS RSA public keys and validates RS256 Bearer tokens.
type Verifier struct {
	Issuer   string
	Audience string
	JWKSURL  string
	Client   *http.Client
	mu       sync.RWMutex
	keys     map[string]*rsa.PublicKey
	fetched  time.Time
}

type jwkSet struct {
	Keys []struct {
		Kty string `json:"kty"`
		Kid string `json:"kid"`
		N   string `json:"n"`
		E   string `json:"e"`
	} `json:"keys"`
}

// NewVerifier creates an OIDC Verifier deriving /.well-known -> /oauth2/jwks when JWKSURL is empty.
func NewVerifier(issuer, audience, jwksURL string) *Verifier {
	iss := strings.TrimRight(issuer, "/")
	if jwksURL == "" && iss != "" {
		jwksURL = iss + "/oauth2/jwks"
	}
	return &Verifier{
		Issuer:   iss,
		Audience: audience,
		JWKSURL:  jwksURL,
		Client:   &http.Client{Timeout: 5 * time.Second},
		keys:     make(map[string]*rsa.PublicKey),
	}
}

// Verify parses and validates an RS256 JWT against cached or fetched JWKS keys.
func (v *Verifier) Verify(token string) (*Claims, error) {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 3 {
		return nil, errors.New("invalid jwt format")
	}
	var hdr struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	hdrBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil || json.Unmarshal(hdrBytes, &hdr) != nil || hdr.Alg != "RS256" {
		return nil, errors.New("unsupported jwt header")
	}
	pub, err := v.keyFor(hdr.Kid)
	if err != nil {
		return nil, err
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, errors.New("invalid jwt signature encoding")
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], sig) != nil {
		return nil, errors.New("invalid jwt signature")
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("invalid jwt payload")
	}
	var raw map[string]any
	if json.Unmarshal(payloadBytes, &raw) != nil {
		return nil, errors.New("malformed jwt claims")
	}
	var c Claims
	if json.Unmarshal(payloadBytes, &c) != nil {
		return nil, errors.New("invalid claims schema")
	}
	if c.Expires > 0 && time.Now().Unix() > c.Expires {
		return nil, errors.New("jwt expired")
	}
	if v.Issuer != "" && strings.TrimRight(c.Issuer, "/") != v.Issuer {
		return nil, fmt.Errorf("issuer mismatch: %s", c.Issuer)
	}
	if v.Audience != "" && !matchesAud(raw["aud"], v.Audience) {
		return nil, errors.New("audience mismatch")
	}
	return &c, nil
}

func matchesAud(aud any, expected string) bool {
	switch val := aud.(type) {
	case string:
		return val == expected
	case []any:
		for _, item := range val {
			if s, ok := item.(string); ok && s == expected {
				return true
			}
		}
	}
	return false
}

func (v *Verifier) keyFor(kid string) (*rsa.PublicKey, error) {
	v.mu.RLock()
	k := v.keys[kid]
	stale := time.Since(v.fetched) > 5*time.Minute
	v.mu.RUnlock()
	if k != nil && !stale {
		return k, nil
	}
	if err := v.refresh(); err != nil {
		return nil, err
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	if k := v.keys[kid]; k != nil {
		return k, nil
	}
	if kid == "" && len(v.keys) == 1 {
		for _, only := range v.keys {
			return only, nil
		}
	}
	return nil, fmt.Errorf("unknown jwk kid %q", kid)
}

func (v *Verifier) refresh() error {
	if v.JWKSURL == "" {
		return errors.New("jwks url not configured")
	}
	resp, err := v.Client.Get(v.JWKSURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("jwks http %d", resp.StatusCode)
	}
	var set jwkSet
	if err := json.NewDecoder(resp.Body).Decode(&set); err != nil {
		return err
	}
	next := make(map[string]*rsa.PublicKey, len(set.Keys))
	for _, entry := range set.Keys {
		if entry.Kty != "RSA" {
			continue
		}
		nb, errN := base64.RawURLEncoding.DecodeString(entry.N)
		eb, errE := base64.RawURLEncoding.DecodeString(entry.E)
		if errN != nil || errE != nil || len(nb) == 0 || len(eb) == 0 {
			continue
		}
		exp := new(big.Int).SetBytes(eb).Int64()
		if exp <= 0 {
			continue
		}
		next[entry.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: int(exp)}
	}
	v.mu.Lock()
	v.keys = next
	v.fetched = time.Now()
	v.mu.Unlock()
	return nil
}
