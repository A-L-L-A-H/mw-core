package hooks

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/golang-jwt/jwt/v5"
)

const (
	oidcDefaultAudience = "mw-identity"
	oidcAccessTTL       = 900
	oidcRefreshTTL      = 2592000
	oidcKeyTTLDays      = 30
)

var oidcKeyMu sync.Mutex

type oidcSigningKey struct {
	Kid        string
	PrivateKey *rsa.PrivateKey
	PublicKey  *rsa.PublicKey
	PrivatePEM string
	PublicPEM  string
	CreatedAt  time.Time
	ExpiresAt  time.Time
}

func oidcAudience() string {
	if v := strings.TrimSpace(os.Getenv("OIDC_AUDIENCE")); v != "" {
		return v
	}
	return oidcDefaultAudience
}

func resolveOIDCIssuer(e *core.RequestEvent) string {
	if v := strings.TrimSpace(os.Getenv("OIDC_ISSUER")); v != "" {
		return strings.TrimRight(v, "/")
	}
	if e != nil && e.Request != nil && e.Request.Host != "" {
		scheme := "http"
		if e.Request.TLS != nil || strings.EqualFold(e.Request.Header.Get("X-Forwarded-Proto"), "https") {
			scheme = "https"
		}
		return scheme + "://" + e.Request.Host
	}
	return "http://127.0.0.1:8090"
}

func newOpaqueOIDCToken(prefix string, numBytes int) string {
	buf := make([]byte, numBytes)
	_, _ = rand.Read(buf)
	return prefix + base64.RawURLEncoding.EncodeToString(buf)
}

func generateOIDCKeyMaterial(ttlDays int) (*oidcSigningKey, error) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	privBytes, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, err
	}
	pubBytes, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		return nil, err
	}
	idBuf := make([]byte, 8)
	_, _ = rand.Read(idBuf)
	now := time.Now().UTC()
	return &oidcSigningKey{
		Kid: "kid-" + hex.EncodeToString(idBuf), PrivateKey: priv, PublicKey: &priv.PublicKey,
		PrivatePEM: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privBytes})),
		PublicPEM:  string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubBytes})),
		CreatedAt:  now, ExpiresAt: now.Add(time.Duration(ttlDays) * 24 * time.Hour),
	}, nil
}

func parseRSAPrivatePEM(pemStr string) (*rsa.PrivateKey, error) {
	blk, _ := pem.Decode([]byte(pemStr))
	if blk == nil {
		return nil, errors.New("invalid private key PEM")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(blk.Bytes)
	if err != nil {
		return x509.ParsePKCS1PrivateKey(blk.Bytes)
	}
	k, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("not an RSA private key")
	}
	return k, nil
}

func parseRSAPublicPEM(pemStr string) (*rsa.PublicKey, error) {
	blk, _ := pem.Decode([]byte(pemStr))
	if blk == nil {
		return nil, errors.New("invalid public key PEM")
	}
	parsed, err := x509.ParsePKIXPublicKey(blk.Bytes)
	if err != nil {
		return nil, err
	}
	k, ok := parsed.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("not an RSA public key")
	}
	return k, nil
}

func ensureOIDCSigningKey(app core.App) (*oidcSigningKey, error) {
	oidcKeyMu.Lock()
	defer oidcKeyMu.Unlock()

	recs, err := app.FindRecordsByFilter("oidcKeys", "status = 'active'", "-created", 1, 0, dbx.Params{})
	if err == nil && len(recs) > 0 {
		r := recs[0]
		privPEM := DecryptWorkflowSecret(app, r.GetString("privateKeyPem"))
		priv, err := parseRSAPrivatePEM(privPEM)
		if err == nil {
			exp, _ := time.Parse(time.RFC3339Nano, r.GetString("expiresAt"))
			if exp.IsZero() || exp.After(time.Now().UTC()) {
				return &oidcSigningKey{
					Kid:        r.GetString("kid"),
					PrivateKey: priv,
					PublicKey:  &priv.PublicKey,
					PrivatePEM: privPEM,
					PublicPEM:  r.GetString("publicKeyPem"),
					ExpiresAt:  exp,
				}, nil
			}
		}
	}
	return rotateOIDCSigningKeyLocked(app)
}

func rotateOIDCSigningKey(app core.App) (*oidcSigningKey, error) {
	oidcKeyMu.Lock()
	defer oidcKeyMu.Unlock()
	return rotateOIDCSigningKeyLocked(app)
}

func rotateOIDCSigningKeyLocked(app core.App) (*oidcSigningKey, error) {
	nowStr := time.Now().UTC().Format(time.RFC3339Nano)
	actives, _ := app.FindRecordsByFilter("oidcKeys", "status = 'active'", "", 20, 0, dbx.Params{})
	for _, r := range actives {
		r.Set("status", "retiring")
		r.Set("retiredAt", nowStr)
		_ = app.Save(r)
	}
	km, err := generateOIDCKeyMaterial(oidcKeyTTLDays)
	if err != nil {
		return nil, err
	}
	col, err := app.FindCollectionByNameOrId("oidcKeys")
	if err != nil {
		return nil, err
	}
	rec := core.NewRecord(col)
	rec.Set("kid", km.Kid)
	rec.Set("privateKeyPem", EncryptSecretValue(app, km.PrivatePEM))
	rec.Set("publicKeyPem", km.PublicPEM)
	rec.Set("status", "active")
	rec.Set("expiresAt", km.ExpiresAt.Format(time.RFC3339Nano))
	if err := app.Save(rec); err != nil {
		return nil, err
	}
	return km, nil
}

func buildOIDCJWKS(app core.App) (map[string]any, error) {
	if _, err := ensureOIDCSigningKey(app); err != nil {
		return nil, err
	}
	recs, err := app.FindRecordsByFilter("oidcKeys", "status = 'active' || status = 'retiring'", "-created", 20, 0, dbx.Params{})
	if err != nil {
		return nil, err
	}
	keys := make([]map[string]any, 0, len(recs))
	for _, r := range recs {
		pub, err := parseRSAPublicPEM(r.GetString("publicKeyPem"))
		if err != nil {
			continue
		}
		keys = append(keys, map[string]any{
			"kty": "RSA",
			"use": "sig",
			"alg": "RS256",
			"kid": r.GetString("kid"),
			"n":   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
			"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
		})
	}
	return map[string]any{"keys": keys}, nil
}

func signOIDCJWT(app core.App, claims jwt.MapClaims, issuer, audience string, ttlSec int) (string, error) {
	km, err := ensureOIDCSigningKey(app)
	if err != nil {
		return "", err
	}
	now := time.Now().UTC()
	claims["iss"] = issuer
	claims["aud"] = audience
	claims["iat"] = now.Unix()
	claims["exp"] = now.Add(time.Duration(ttlSec) * time.Second).Unix()
	if _, ok := claims["jti"]; !ok {
		claims["jti"] = newOpaqueOIDCToken("jti_", 12)
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok.Header["kid"] = km.Kid
	return tok.SignedString(km.PrivateKey)
}

func verifyOIDCJWT(app core.App, tokenStr, audience string) (jwt.MapClaims, error) {
	opts := []jwt.ParserOption{jwt.WithValidMethods([]string{"RS256"})}
	if audience != "" {
		opts = append(opts, jwt.WithAudience(audience))
	}
	parsed, err := jwt.Parse(tokenStr, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		if kid == "" {
			return nil, errors.New("missing kid")
		}
		rec, err := app.FindFirstRecordByData("oidcKeys", "kid", kid)
		if err != nil || (rec.GetString("status") != "active" && rec.GetString("status") != "retiring") {
			return nil, errors.New("unknown signing key")
		}
		return parseRSAPublicPEM(rec.GetString("publicKeyPem"))
	}, opts...)
	if err != nil || !parsed.Valid {
		return nil, fmt.Errorf("invalid token: %w", err)
	}
	claims, ok := parsed.Claims.(jwt.MapClaims)
	if !ok {
		return nil, errors.New("invalid claims")
	}
	return claims, nil
}
