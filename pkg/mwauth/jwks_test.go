package mwauth

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func signTestJWT(t *testing.T, priv *rsa.PrivateKey, kid string, claims map[string]any) string {
	t.Helper()
	h, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT", "kid": kid})
	p, _ := json.Marshal(claims)
	head := base64.RawURLEncoding.EncodeToString(h)
	body := base64.RawURLEncoding.EncodeToString(p)
	digest := sha256.Sum256([]byte(head + "." + body))
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return head + "." + body + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func TestVerifyRS256(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"keys": []map[string]any{{
				"kty": "RSA",
				"kid": "k1",
				"n":   base64.RawURLEncoding.EncodeToString(priv.N.Bytes()),
				"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(priv.E)).Bytes()),
			}},
		})
	}))
	defer srv.Close()

	v := NewVerifier("https://doodlebook.apps.e-isp.id", "mw-identity", srv.URL)
	tok := signTestJWT(t, priv, "k1", map[string]any{
		"sub":  "user1",
		"tid":  "t1",
		"role": "owner",
		"iss":  "https://doodlebook.apps.e-isp.id",
		"aud":  "mw-identity",
		"exp":  time.Now().Add(time.Hour).Unix(),
	})
	c, err := v.Verify(tok)
	if err != nil || c.Subject != "user1" || c.TenantID != "t1" {
		t.Fatalf("expected valid claims, got %+v err=%v", c, err)
	}

	expired := signTestJWT(t, priv, "k1", map[string]any{
		"sub": "user1", "iss": "https://doodlebook.apps.e-isp.id", "aud": "mw-identity", "exp": time.Now().Add(-time.Minute).Unix(),
	})
	if _, err := v.Verify(expired); err == nil {
		t.Fatal("expected expired error")
	}
}
