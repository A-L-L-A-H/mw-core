package hooks

import (
	"encoding/json"
	"html"
	"net/http"
	"net/url"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// OIDCIdentity registers OIDC Provider, JWKS, API key, and tenant administration routes.
func OIDCIdentity(app core.App) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.GET("/.well-known/openid-configuration", handleOIDCDiscovery)
		se.Router.GET("/oauth2/jwks", handleOIDCJWKS)
		se.Router.GET("/.well-known/jwks.json", handleOIDCJWKS)

		oauth := se.Router.Group("/oauth2").Unbind(apis.DefaultRejectUnknownTokenMiddlewareId)
		oauth.GET("/authorize", handleOIDCAuthorizeGet)
		oauth.POST("/authorize", handleOIDCAuthorizePost)
		oauth.POST("/token", handleOIDCToken)
		oauth.POST("/introspect", handleOIDCIntrospect)
		oauth.POST("/revoke", handleOIDCRevoke)
		oauth.GET("/userinfo", handleOIDCUserInfo)

		v1 := se.Router.Group("/v1").Unbind(apis.DefaultRejectUnknownTokenMiddlewareId)
		v1.POST("/auth/login", handleOIDCLogin)
		v1.POST("/auth/register", handleOIDCRegister)
		v1.GET("/apikeys", handleOIDCListApiKeys)
		v1.POST("/apikeys", handleOIDCCreateApiKey)
		v1.DELETE("/apikeys/{id}", handleOIDCRevokeApiKey)
		v1.POST("/apikeys/introspect", handleOIDCIntrospectApiKey)

		adm := v1.Group("/admin").Unbind(apis.DefaultRejectUnknownTokenMiddlewareId)
		adm.GET("/clients", handleOIDCListClients)
		adm.POST("/clients", handleOIDCCreateClient)
		adm.DELETE("/clients/{id}", handleOIDCDeleteClient)
		adm.GET("/tenants", handleOIDCListTenants)
		adm.POST("/tenants", handleOIDCCreateTenant)
		adm.GET("/tenants/{id}", handleOIDCGetTenant)
		adm.PATCH("/tenants/{id}", handleOIDCUpdateTenant)
		adm.DELETE("/tenants/{id}", handleOIDCDeleteTenant)
		adm.GET("/tenants/{id}/members", handleOIDCListMembers)
		adm.POST("/tenants/{id}/members", handleOIDCAddMember)
		adm.PATCH("/tenants/{id}/members/{userId}", handleOIDCUpdateMember)
		adm.DELETE("/tenants/{id}/members/{userId}", handleOIDCDeleteMember)
		adm.GET("/tenants/{id}/audit", handleOIDCTenantAudit)
		adm.GET("/keys", handleOIDCListKeys)
		adm.POST("/keys/rotate", handleOIDCRotateKeys)
		return se.Next()
	})
}

func handleOIDCDiscovery(e *core.RequestEvent) error {
	iss := resolveOIDCIssuer(e)
	return e.JSON(http.StatusOK, map[string]any{
		"issuer":                                iss,
		"authorization_endpoint":                iss + "/oauth2/authorize",
		"token_endpoint":                        iss + "/oauth2/token",
		"userinfo_endpoint":                     iss + "/oauth2/userinfo",
		"jwks_uri":                              iss + "/oauth2/jwks",
		"introspection_endpoint":                iss + "/oauth2/introspect",
		"revocation_endpoint":                   iss + "/oauth2/revoke",
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code", "refresh_token", "client_credentials"},
		"code_challenge_methods_supported":      []string{"S256", "plain"},
		"scopes_supported":                      []string{"openid", "profile", "email", "tenant", "admin"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"token_endpoint_auth_methods_supported": []string{"client_secret_basic", "client_secret_post", "none"},
	})
}

func handleOIDCJWKS(e *core.RequestEvent) error {
	jwks, err := buildOIDCJWKS(e.App)
	if err != nil {
		return e.InternalServerError("Failed to build JWKS", err)
	}
	return e.JSON(http.StatusOK, jwks)
}

func findActiveOIDCClient(app core.App, clientID string) (*core.Record, error) {
	rec, err := app.FindFirstRecordByData("oidcClients", "clientId", clientID)
	if err != nil || rec.GetString("status") == "deleted" {
		return nil, http.ErrNoCookie
	}
	return rec, nil
}

func jsonStringSlice(rec *core.Record, field string) []string {
	var out []string
	_ = rec.UnmarshalJSONField(field, &out)
	return out
}

func sliceContains(items []string, target string) bool {
	for _, it := range items {
		if it == target {
			return true
		}
	}
	return false
}

func handleOIDCAuthorizeGet(e *core.RequestEvent) error {
	q := e.Request.URL.Query()
	client, err := findActiveOIDCClient(e.App, q.Get("client_id"))
	if err != nil {
		return e.BadRequestError("Unknown OAuth client", nil)
	}
	if !sliceContains(jsonStringSlice(client, "redirectUris"), q.Get("redirect_uri")) {
		return e.BadRequestError("redirect_uri is not registered", nil)
	}
	if q.Get("code_challenge") == "" {
		return e.BadRequestError("PKCE code_challenge is required", nil)
	}
	var hidden strings.Builder
	for k, vals := range q {
		if k == "email" || k == "password" || len(vals) == 0 {
			continue
		}
		hidden.WriteString(`<input type="hidden" name="` + html.EscapeString(k) + `" value="` + html.EscapeString(vals[0]) + `">`)
	}
	e.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
	return e.String(http.StatusOK, `<!doctype html><html><head><meta charset="utf-8"><title>Sign in</title></head><body><h2>Sign in</h2><p>App <strong>`+html.EscapeString(q.Get("client_id"))+`</strong> requests access.</p><form method="post" action="/oauth2/authorize">`+hidden.String()+`<label>Email <input name="email" type="email" required></label><label>Password <input name="password" type="password" required></label><button type="submit">Authorize</button></form></body></html>`)
}

func handleOIDCAuthorizePost(e *core.RequestEvent) error {
	vals := readRequestParams(e)
	client, err := findActiveOIDCClient(e.App, vals["client_id"])
	if err != nil {
		return e.BadRequestError("Unknown OAuth client", nil)
	}
	if !sliceContains(jsonStringSlice(client, "redirectUris"), vals["redirect_uri"]) {
		return e.BadRequestError("redirect_uri is not registered", nil)
	}
	if vals["code_challenge"] == "" {
		return e.BadRequestError("PKCE code_challenge is required", nil)
	}
	userID, err := resolveAuthorizeUser(e, vals)
	if err != nil {
		return e.UnauthorizedError("Authentication required", err)
	}
	tenantID := client.GetString("tenantId")
	role, err := checkOIDCMembershipOrAdmin(e.App, userID, tenantID)
	if err != nil {
		return e.ForbiddenError("Not a member of the client tenant", err)
	}
	allowedScopes := jsonStringSlice(client, "scopes")
	var scopes []string
	for _, s := range strings.Fields(vals["scope"]) {
		if sliceContains(allowedScopes, s) {
			scopes = append(scopes, s)
		}
	}
	if len(scopes) == 0 {
		scopes = []string{"openid"}
	}
	code := newOpaqueOIDCToken("code_", 32)
	method := "S256"
	if vals["code_challenge_method"] == "plain" {
		method = "plain"
	}
	col, err := e.App.FindCollectionByNameOrId("oidcAuthCodes")
	if err != nil {
		return err
	}
	rec := core.NewRecord(col)
	rec.Set("clientId", client.GetString("clientId"))
	rec.Set("userId", userID)
	rec.Set("tenantId", tenantID)
	rec.Set("codeHash", sha256HexStr(code))
	rec.Set("codeChallenge", vals["code_challenge"])
	rec.Set("codeChallengeMethod", method)
	scopesRaw, _ := json.Marshal(scopes)
	rec.Set("scopes", string(scopesRaw))
	rec.Set("redirectUri", vals["redirect_uri"])
	rec.Set("nonce", vals["nonce"])
	rec.Set("used", false)
	rec.Set("expiresAt", time.Now().UTC().Add(10*time.Minute).Format(time.RFC3339Nano))
	if err := e.App.Save(rec); err != nil {
		return e.InternalServerError("Failed to save auth code", err)
	}
	appendOIDCAudit(e.App, tenantID, userID, "oauth_authorize", "oauth_client", client.Id, map[string]any{"client_id": client.GetString("clientId"), "role": role, "scopes": scopes})
	u, err := url.Parse(vals["redirect_uri"])
	if err != nil {
		return e.BadRequestError("Invalid redirect_uri", err)
	}
	q := u.Query()
	q.Set("code", code)
	if vals["state"] != "" {
		q.Set("state", vals["state"])
	}
	u.RawQuery = q.Encode()
	return e.Redirect(http.StatusFound, u.String())
}

func sha256HexStr(s string) string { return sha256HexBytes([]byte(s)) }

var _ = dbx.Params{}
