package hooks

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

type oidcCaller struct {
	UserID        string
	TenantID      string
	Role          string
	Email         string
	Scopes        []string
	PlatformAdmin bool
	IsPBAdmin     bool
}

func readRequestParams(e *core.RequestEvent) map[string]string {
	out := map[string]string{}
	ct := strings.ToLower(e.Request.Header.Get("Content-Type"))
	raw, _ := io.ReadAll(io.LimitReader(e.Request.Body, 1<<20))
	if strings.Contains(ct, "application/x-www-form-urlencoded") {
		if parsed, err := url.ParseQuery(string(raw)); err == nil {
			for k, v := range parsed {
				if len(v) > 0 {
					out[k] = v[0]
				}
			}
			return out
		}
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) == nil {
		for k, v := range m {
			if s, ok := v.(string); ok {
				out[k] = s
			}
		}
	}
	return out
}

func extractClientCreds(e *core.RequestEvent, vals map[string]string) (string, string) {
	auth := e.Request.Header.Get("Authorization")
	if strings.HasPrefix(auth, "Basic ") {
		if dec, err := base64.StdEncoding.DecodeString(strings.TrimSpace(auth[6:])); err == nil {
			if idx := strings.IndexByte(string(dec), ':'); idx >= 0 {
				return string(dec[:idx]), string(dec[idx+1:])
			}
		}
	}
	return vals["client_id"], vals["client_secret"]
}

func verifyOIDCClient(app core.App, clientID, clientSecret string) (*core.Record, error) {
	if clientID == "" {
		return nil, errors.New("client_id required")
	}
	rec, err := findActiveOIDCClient(app, clientID)
	if err != nil {
		return nil, errors.New("unknown client")
	}
	if rec.GetString("tokenEndpointAuthMethod") != "none" {
		if clientSecret == "" || !timingSafeEqualHex(sha256HexStr(clientSecret), rec.GetString("clientSecretHash")) {
			return nil, errors.New("invalid client secret")
		}
	}
	return rec, nil
}

func resolveAuthorizeUser(e *core.RequestEvent, vals map[string]string) (string, error) {
	if e.Auth != nil {
		return e.Auth.Id, nil
	}
	if caller, err := resolveOIDCCaller(e); err == nil && caller.UserID != "" {
		return caller.UserID, nil
	}
	u, err := e.App.FindAuthRecordByEmail("users", strings.TrimSpace(vals["email"]))
	if err != nil || !u.ValidatePassword(vals["password"]) {
		return "", errors.New("invalid credentials")
	}
	return u.Id, nil
}

func checkOIDCMembershipOrAdmin(app core.App, userID, tenantID string) (string, error) {
	recs, err := app.FindRecordsByFilter("oidcMemberships", "tenantId = {:t} && userId = {:u}", "", 1, 0, dbx.Params{"t": tenantID, "u": userID})
	if err == nil && len(recs) > 0 {
		return recs[0].GetString("role"), nil
	}
	if u, err := app.FindRecordById("users", userID); err == nil {
		if u.IsSuperuser() {
			return "owner", nil
		}
		if _, err := app.FindFirstRecordByData("maintainers", "user", u.Id); err == nil {
			return "owner", nil
		}
	}
	return "", errors.New("not a tenant member")
}

func lookupUserSummary(app core.App, userID string) (string, string, bool) {
	u, err := app.FindRecordById("users", userID)
	if err != nil {
		return "", "", false
	}
	padmin := u.IsSuperuser()
	if !padmin {
		_, err := app.FindFirstRecordByData("maintainers", "user", u.Id)
		padmin = err == nil
	}
	return u.GetString("email"), u.GetString("name"), padmin
}

func resolveOIDCCaller(e *core.RequestEvent) (*oidcCaller, error) {
	if e.Auth != nil {
		pbRole := ResolveRequestRole(e, "")
		isPBAdmin := HasMinRole(pbRole, "admin")
		padmin := HasMinRole(pbRole, "owner")
		tenantID := strings.TrimSpace(e.Request.Header.Get("X-Tenant-Id"))
		role := ""
		if tenantID == "" {
			if recs, err := e.App.FindRecordsByFilter("oidcMemberships", "userId = {:u}", "created", 1, 0, dbx.Params{"u": e.Auth.Id}); err == nil && len(recs) > 0 {
				tenantID = recs[0].GetString("tenantId")
				role = recs[0].GetString("role")
			} else if isPBAdmin {
				if ts, err := e.App.FindRecordsByFilter("oidcTenants", "status != 'deleted'", "created", 1, 0, dbx.Params{}); err == nil && len(ts) > 0 {
					tenantID = ts[0].Id
				}
				role = "owner"
			}
		}
		return &oidcCaller{UserID: e.Auth.Id, TenantID: tenantID, Role: defaultString(role, pbRole), Email: e.Auth.GetString("email"), PlatformAdmin: padmin, IsPBAdmin: isPBAdmin}, nil
	}
	auth := e.Request.Header.Get("Authorization")
	if !strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return nil, errors.New("bearer token required")
	}
	tok := strings.TrimSpace(auth[7:])
	claims, err := verifyOIDCJWT(e.App, tok, oidcAudience())
	if err != nil {
		return nil, err
	}
	sub, _ := claims["sub"].(string)
	tid, _ := claims["tid"].(string)
	role, _ := claims["role"].(string)
	email, _ := claims["email"].(string)
	scopeStr, _ := claims["scope"].(string)
	padmin, _ := claims["padmin"].(bool)
	return &oidcCaller{UserID: sub, TenantID: tid, Role: defaultString(role, "member"), Email: email, Scopes: strings.Fields(scopeStr), PlatformAdmin: padmin}, nil
}

func handleOIDCIntrospect(e *core.RequestEvent) error {
	vals := readRequestParams(e)
	tok := vals["token"]
	if tok == "" {
		return e.JSON(http.StatusOK, map[string]any{"active": false})
	}
	if strings.HasPrefix(tok, "mwi_") {
		return introspectMwiKeyResponse(e, tok, false)
	}
	claims, err := verifyOIDCJWT(e.App, tok, oidcAudience())
	if err != nil {
		return e.JSON(http.StatusOK, map[string]any{"active": false})
	}
	if rec, err := e.App.FindFirstRecordByData("oidcTokens", "accessTokenHash", sha256HexStr(tok)); err == nil && rec.GetBool("revoked") {
		return e.JSON(http.StatusOK, map[string]any{"active": false})
	}
	return e.JSON(http.StatusOK, map[string]any{
		"active": true, "token_type": "Bearer", "sub": claims["sub"], "tenant_id": claims["tid"],
		"client_id": claims["client_id"], "scope": claims["scope"], "exp": claims["exp"], "iat": claims["iat"], "iss": claims["iss"], "aud": claims["aud"],
	})
}

func handleOIDCRevoke(e *core.RequestEvent) error {
	vals := readRequestParams(e)
	tok := vals["token"]
	if strings.HasPrefix(tok, "mwi_") {
		if rec, err := e.App.FindFirstRecordByData("oidcApiKeys", "keyHash", sha256HexStr(tok)); err == nil {
			rec.Set("status", "revoked")
			rec.Set("revokedAt", time.Now().UTC().Format(time.RFC3339Nano))
			_ = e.App.Save(rec)
			appendOIDCAudit(e.App, rec.GetString("tenantId"), rec.GetString("userId"), "apikey_revoked", "api_key", rec.Id, map[string]any{"via": "oauth2/revoke"})
		}
		return e.JSON(http.StatusOK, map[string]any{"ok": true})
	}
	clientID, clientSecret := extractClientCreds(e, vals)
	client, err := verifyOIDCClient(e.App, clientID, clientSecret)
	if err != nil {
		return e.UnauthorizedError("Invalid client", err)
	}
	h := sha256HexStr(tok)
	recs, _ := e.App.FindRecordsByFilter("oidcTokens", "clientId = {:c} && (accessTokenHash = {:h} || refreshTokenHash = {:h})", "", 10, 0, dbx.Params{"c": client.GetString("clientId"), "h": h})
	for _, r := range recs {
		r.Set("revoked", true)
		_ = e.App.Save(r)
	}
	return e.JSON(http.StatusOK, map[string]any{"ok": true})
}

func handleOIDCUserInfo(e *core.RequestEvent) error {
	caller, err := resolveOIDCCaller(e)
	if err != nil {
		return e.UnauthorizedError("Bearer token required", err)
	}
	email, name, _ := lookupUserSummary(e.App, caller.UserID)
	return e.JSON(http.StatusOK, map[string]any{
		"sub": caller.UserID, "email": defaultString(email, caller.Email), "email_verified": true,
		"name": name, "tenant_id": caller.TenantID, "role": caller.Role, "scope": strings.Join(caller.Scopes, " "),
	})
}
