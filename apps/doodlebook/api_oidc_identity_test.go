package doodlebook

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func buildTestHandler(t *testing.T, app core.App) http.Handler {
	t.Helper()
	pbRouter, err := apis.NewRouter(app)
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}
	var mux http.Handler
	se := &core.ServeEvent{App: app, Router: pbRouter}
	if err := app.OnServe().Trigger(se, func(e *core.ServeEvent) error {
		var buildErr error
		mux, buildErr = e.Router.BuildMux()
		return buildErr
	}); err != nil {
		t.Fatalf("OnServe: %v", err)
	}
	return mux
}

func doReq(t *testing.T, mux http.Handler, method, path, body string, headers map[string]string, wantStatus int) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" && headers["Content-Type"] == "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != wantStatus {
		t.Fatalf("%s %s: status=%d want=%d body=%s", method, path, rec.Code, wantStatus, rec.Body.String())
	}
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec, out
}

func pkceS256(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func TestOIDCIdentityFullFlowAndAudit(t *testing.T) {
	t.Setenv("DOODLEBOOK_VAULT_KEY", "unit-oidc-vault-key")

	app := setupMigratedTestApp(t)
	defer app.Cleanup()
	mux := buildTestHandler(t, app)

	// 1. Discovery & JWKS
	_, disc := doReq(t, mux, http.MethodGet, "/.well-known/openid-configuration", "", nil, 200)
	if disc["jwks_uri"] == "" {
		t.Fatalf("missing jwks_uri in discovery: %v", disc)
	}
	_, jwks := doReq(t, mux, http.MethodGet, "/oauth2/jwks", "", nil, 200)
	if keys, _ := jwks["keys"].([]any); len(keys) == 0 {
		t.Fatalf("expected >=1 JWK in /oauth2/jwks")
	}
	doReq(t, mux, http.MethodGet, "/.well-known/jwks.json", "", nil, 200)

	// 2. Register & Login
	_, reg := doReq(t, mux, http.MethodPost, "/v1/auth/register",
		`{"email":"oidc-owner@example.com","password":"Str0ngPassword123!","name":"OIDC Owner","tenant_slug":"acme-id","tenant_name":"Acme Identity"}`, nil, 200)
	regTenant, _ := reg["tenant"].(map[string]any)
	tenantID, _ := regTenant["id"].(string)

	_, login := doReq(t, mux, http.MethodPost, "/v1/auth/login",
		`{"email":"oidc-owner@example.com","password":"Str0ngPassword123!","tenant_slug":"acme-id"}`, nil, 200)
	sessionJWT, _ := login["access_token"].(string)
	bearer := map[string]string{"Authorization": "Bearer " + sessionJWT}

	// 3. Create OAuth client
	_, cli := doReq(t, mux, http.MethodPost, "/v1/admin/clients",
		`{"name":"Demo App","redirect_uris":["http://localhost:3000/cb"],"grant_types":["authorization_code","refresh_token","client_credentials"],"scopes":["openid","profile","email","tenant"]}`,
		bearer, 200)
	clientID, _ := cli["client_id"].(string)
	clientSecret, _ := cli["client_secret"].(string)

	// 4. Authorize (PKCE S256) -> Code -> Token -> UserInfo -> Introspect -> Refresh -> Revoke
	verifier := "pkce-verifier-0123456789abcdef"
	authRec, _ := doReq(t, mux, http.MethodPost, "/oauth2/authorize", url.Values{
		"client_id": {clientID}, "redirect_uri": {"http://localhost:3000/cb"},
		"code_challenge": {pkceS256(verifier)}, "code_challenge_method": {"S256"},
		"scope": {"openid email tenant"}, "state": {"st-1"},
	}.Encode(), map[string]string{"Authorization": "Bearer " + sessionJWT, "Content-Type": "application/x-www-form-urlencoded"}, 302)
	u, _ := url.Parse(authRec.Header().Get("Location"))
	authCode := u.Query().Get("code")
	if !strings.HasPrefix(authCode, "code_") || u.Query().Get("state") != "st-1" {
		t.Fatalf("unexpected authorize redirect: %s", authRec.Header().Get("Location"))
	}

	_, tokRes := doReq(t, mux, http.MethodPost, "/oauth2/token", url.Values{
		"grant_type": {"authorization_code"}, "code": {authCode}, "redirect_uri": {"http://localhost:3000/cb"},
		"code_verifier": {verifier}, "client_id": {clientID}, "client_secret": {clientSecret},
	}.Encode(), map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, 200)
	accessTok, _ := tokRes["access_token"].(string)
	refreshTok, _ := tokRes["refresh_token"].(string)
	if accessTok == "" || refreshTok == "" || tokRes["id_token"] == "" {
		t.Fatalf("missing tokens in response: %v", tokRes)
	}

	_, ui := doReq(t, mux, http.MethodGet, "/oauth2/userinfo", "", map[string]string{"Authorization": "Bearer " + accessTok}, 200)
	if ui["email"] != "oidc-owner@example.com" || ui["tenant_id"] != tenantID {
		t.Fatalf("unexpected userinfo: %v", ui)
	}
	_, intro := doReq(t, mux, http.MethodPost, "/oauth2/introspect", `{"token":"`+accessTok+`"}`, nil, 200)
	if intro["active"] != true || intro["tenant_id"] != tenantID {
		t.Fatalf("expected active introspect: %v", intro)
	}

	_, refRes := doReq(t, mux, http.MethodPost, "/oauth2/token",
		`{"grant_type":"refresh_token","refresh_token":"`+refreshTok+`","client_id":"`+clientID+`","client_secret":"`+clientSecret+`"}`, nil, 200)
	newAccess, _ := refRes["access_token"].(string)
	doReq(t, mux, http.MethodPost, "/oauth2/token",
		`{"grant_type":"refresh_token","refresh_token":"`+refreshTok+`","client_id":"`+clientID+`","client_secret":"`+clientSecret+`"}`, nil, 400)

	doReq(t, mux, http.MethodPost, "/oauth2/revoke",
		`{"token":"`+newAccess+`","client_id":"`+clientID+`","client_secret":"`+clientSecret+`"}`, nil, 200)
	_, afterRev := doReq(t, mux, http.MethodPost, "/oauth2/introspect", `{"token":"`+newAccess+`"}`, nil, 200)
	if afterRev["active"] != false {
		t.Fatalf("expected revoked token inactive: %v", afterRev)
	}

	// 5. Client Credentials M2M
	_, m2m := doReq(t, mux, http.MethodPost, "/oauth2/token",
		`{"grant_type":"client_credentials","client_id":"`+clientID+`","client_secret":"`+clientSecret+`","scope":"tenant"}`, nil, 200)
	if m2m["access_token"] == "" {
		t.Fatalf("expected M2M access_token")
	}

	// 6. mwi_ API Key lifecycle + introspect + revoke
	_, keyRes := doReq(t, mux, http.MethodPost, "/v1/apikeys",
		`{"app_id":"billing","label":"CI key","scopes":["tenant","billing"]}`, bearer, 200)
	rawKey, _ := keyRes["key"].(string)
	keyID, _ := keyRes["id"].(string)
	_, ki1 := doReq(t, mux, http.MethodPost, "/v1/apikeys/introspect", `{"token":"`+rawKey+`"}`, nil, 200)
	if ki1["active"] != true || ki1["tenant_slug"] != "acme-id" {
		t.Fatalf("expected active mwi key: %v", ki1)
	}
	_, ki2 := doReq(t, mux, http.MethodPost, "/oauth2/introspect", `{"token":"`+rawKey+`"}`, nil, 200)
	if ki2["active"] != true || ki2["token_type"] != "api_key" {
		t.Fatalf("expected active mwi key via oauth2/introspect: %v", ki2)
	}
	doReq(t, mux, http.MethodDelete, "/v1/apikeys/"+keyID, "", bearer, 200)
	_, ki3 := doReq(t, mux, http.MethodPost, "/v1/apikeys/introspect", `{"token":"`+rawKey+`"}`, nil, 200)
	if ki3["active"] != false {
		t.Fatalf("expected revoked mwi key inactive")
	}

	// 7. Key Rotation & Hash-chained oidcAudit
	pbAdmin := map[string]string{"Authorization": getAuthToken(t, "users", "test@example.com")}
	doReq(t, mux, http.MethodPost, "/v1/admin/keys/rotate", "", pbAdmin, 200)
	_, jwksAfter := doReq(t, mux, http.MethodGet, "/oauth2/jwks", "", nil, 200)
	if arr, _ := jwksAfter["keys"].([]any); len(arr) < 2 {
		t.Fatalf("expected >=2 keys in JWKS after rotation, got %d", len(arr))
	}

	auditRecs, err := app.FindRecordsByFilter("oidcAudit", "tenantId = {:t}", "created", 50, 0, dbx.Params{"t": tenantID})
	if err != nil || len(auditRecs) < 3 {
		t.Fatalf("expected >=3 oidcAudit records, got %d err=%v", len(auditRecs), err)
	}
	prev := "genesis"
	for _, r := range auditRecs {
		if r.GetString("prevHash") != prev {
			t.Fatalf("broken hash chain: got prevHash=%q, want %q", r.GetString("prevHash"), prev)
		}
		prev = r.GetString("entryHash")
	}
	doReq(t, mux, http.MethodGet, "/v1/admin/tenants/"+tenantID+"/audit", "", bearer, 200)
}
